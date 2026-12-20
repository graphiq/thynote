// Package app wires the services together and exposes them to the UI.
// The bound API types are deliberately thin: validation and logic live in
// the domain packages, so the CLI and evals use exactly the same code.
package app

import (
	"context"
	"database/sql"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"thynote/internal/agent"
	"thynote/internal/llm/ollama"
	"thynote/internal/localai"
	"thynote/internal/media"
	"thynote/internal/notes"
	"thynote/internal/providers"
	"thynote/internal/schedule"
	"thynote/internal/search"
	"thynote/internal/secrets"
	"thynote/internal/settings"
	"thynote/internal/smarttasks"
	"thynote/internal/store"
	"thynote/internal/syncer"
	"thynote/internal/tasks"
	"thynote/internal/telemetry"
	"thynote/internal/transfer"
	"thynote/internal/vault"
	"thynote/internal/window"
)

type App struct {
	ctx     context.Context // the window's, once Startup has run; never nil
	started atomic.Bool     // there is a window to send events to
	db      *sql.DB

	notes    *notes.Service
	tasks    *tasks.Service
	schedule *schedule.Service
	search   *search.Service
	indexer  *search.Indexer
	settings *settings.Store
	secrets  secrets.Store
	rec      *telemetry.Recorder
	reports  *telemetry.Reporter
	journal  *agent.Journal
	runner   *agent.Runner
	approver *uiApprover
	local    *localai.Manager
	media    *media.Store
	vault    *vault.Vault
	scanner  *smarttasks.Scanner
	smart    smartRunner

	embedding atomic.Pointer[search.Embedding]
	derive    chan string // note ids whose tasks need re-extraction
	runs      sync.Map    // agent request id → context.CancelFunc
	sync      *syncer.Engine
	dbPath    string
	restored  bool // a staged backup was swapped in at this launch
}

func New(dbPath string) (*App, error) {
	// A restore staged last session takes over before the database opens.
	restored, err := transfer.ApplyPendingRestore(dbPath)
	if err != nil {
		return nil, err
	}
	db, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	// The page can call in before Startup has run. With a nil context that
	// would panic inside database/sql while it holds its lock, and every call
	// after it would hang.
	a := &App{ctx: context.Background(), db: db, secrets: secrets.Keyring{}, derive: make(chan string, 256), dbPath: dbPath, restored: restored}
	if a.media, err = media.New(filepath.Join(filepath.Dir(dbPath), "media")); err != nil {
		return nil, err
	}
	a.settings = settings.NewStore(db)
	cfg, _ := a.settings.Load(context.Background())

	a.rec = telemetry.NewRecorder(db, cfg.LocalMetrics)
	a.reports = telemetry.NewReporter(db)
	a.notes = notes.NewService(db)
	if a.vault, err = vault.New(db, a.notes, a.media, filepath.Dir(dbPath)); err != nil {
		return nil, err
	}
	a.vault.CloseAfter(minutes(cfg.VaultMinutes))
	a.vault.OnState = func(open bool) { a.emit("vault:changed", open) }
	a.tasks = tasks.NewService(db, cfg.DayFirstDates)
	// Every change to tasks, whoever makes it (the assistant and its undo
	// included), refreshes an open task list.
	a.tasks.OnChange(func(id string) {
		a.emit("tasks:changed", id)
		a.kickSync()
	})
	a.scanner = smarttasks.New(db, a.tasks)
	a.schedule = schedule.NewService(db)
	a.setEmbedding(cfg)
	a.search = search.NewService(db, a.rec, func() search.Embedding { return *a.embedding.Load() })
	a.indexer = search.NewIndexer(a.search, a.notes)
	a.indexer.OnIndexed = func(id string) { a.emit("index:updated", id) }
	a.journal = agent.NewJournal(db)
	a.approver = newUIApprover(a.emit)
	a.local = localai.New(
		func() string { return a.config().OllamaURL },
		func(p localai.Progress) { a.emit("localai:pull", p) },
	)
	a.local.Token = func() string { key, _ := a.secrets.Get("ollama"); return key }
	a.runner = agent.NewRunner(agent.Toolset(agent.Deps{
		Notes: a.notes, Search: a.search, Tasks: a.tasks, Schedule: a.schedule, Reports: a.reports,
	}), a.journal, a.approver, a.rec)

	// Derived data follows note changes without the notes package knowing.
	// Folder changes touch no note, but the file tree must follow them.
	a.notes.OnFolders(func() {
		a.emit("notes:changed", "")
		a.kickSync()
	})
	a.notes.OnChange(func(c notes.Change) {
		a.emit("notes:changed", c.NoteID) // the file tree follows edits made anywhere, the agent included
		a.indexer.Enqueue(c.NoteID)
		if !c.Deleted && !c.Imported && !c.Synced {
			a.queueSmartScan(c.NoteID) // waits for a pause; no-op when the feature is off
		}
		if c.Synced {
			return // its tasks are worked out when the whole batch has arrived
		}
		a.kickSync()
		select {
		case a.derive <- c.NoteID:
		default: // queue full: the next save of that note catches up
		}
	})
	a.sync, err = syncer.New(context.Background(), syncer.Config{
		DB: db, Notes: a.notes, Media: a.media, Secrets: a.secrets, DBPath: dbPath, Restored: restored,
		OnStatus: func(s syncer.Status) { a.emit("sync:status", s) },
		OnApplied: func(ids []string, tasks, schedule bool) {
			for _, id := range ids {
				if _, plain, err := a.notes.Plain(context.Background(), id); err == nil {
					a.tasks.SyncNote(context.Background(), id, plain)
				}
			}
			if tasks {
				a.emit("tasks:changed", "")
			}
			if schedule {
				a.emit("schedule:changed", "")
			}
		},
	})
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (a *App) kickSync() {
	if a.sync != nil {
		a.sync.Kick()
	}
}

// StartupLook is the saved settings the window needs before the page loads:
// the theme's background, so it opens without a flash.
func (a *App) StartupLook() settings.Settings {
	cfg, err := a.settings.Load(context.Background())
	if err != nil {
		return settings.Defaults()
	}
	return cfg
}

// SavedWindow is the window's size, position and state from last time.
func (a *App) SavedWindow() window.State {
	return window.Load(window.Path(a.dbPath))
}

// BeforeClose remembers the window while it still exists. It never stops the
// close, and failing to save only means the old position comes back.
func (a *App) BeforeClose(ctx context.Context) (prevent bool) {
	_ = window.Save(ctx, window.Path(a.dbPath))
	return false
}

// Startup is called by Wails once the window exists.
func (a *App) Startup(ctx context.Context) {
	window.Restore(ctx, a.SavedWindow()) // first: the window isn't visible yet
	a.ctx = ctx
	a.started.Store(true)
	a.indexer.Start(ctx)
	go a.deriveLoop(ctx)
	go a.cleanup(ctx)
	go a.vault.Run(ctx)
	go func() {
		if a.ensureOllama(ctx) {
			a.indexer.Reload(ctx) // vectors couldn't be built while it was down
		}
		a.search.Warm() // first search of the session shouldn't wait on a cold model
	}()
	go a.keepModelsLoaded(ctx)
	if err := a.sync.Start(ctx); err != nil {
		a.rec.Record("sync.start_failed", 1, nil)
	}
}

// keepModelsLoaded renews "until I quit" while thynote runs: the models it
// uses get a short lease (ollama.ForeverLease) renewed every 10 minutes, so
// they stay loaded for the session, and if thynote crashes they're freed
// within the lease instead of held until Ollama restarts.
func (a *App) keepModelsLoaded(ctx context.Context) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		cfg := a.config()
		if cfg.KeepAlive != "forever" {
			continue
		}
		var models []string
		if cfg.ChatProvider == "ollama" {
			models = append(models, cfg.ChatModel)
		}
		if cfg.SmartTasks == "local" || cfg.SelectionModel == "local" {
			models = append(models, cfg.LocalModel)
		}
		if len(models) > 0 {
			a.local.KeepLoaded(ctx, models, ollama.ForeverLease, cfg.LocalContext)
		}
	}
}

// Shutdown frees local model memory and stops anything thynote started,
// within a bounded time so closing the window never hangs.
func (a *App) Shutdown(context.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cfg := a.config()
	var ours []string
	if cfg.ChatProvider == "ollama" {
		ours = append(ours, cfg.ChatModel)
	}
	if cfg.EmbedProvider == "ollama" {
		ours = append(ours, cfg.EmbedModel)
	}
	a.local.Shutdown(ctx, ours)
	a.sync.Stop()
	a.vault.Close()
	a.rec.Close()
	a.db.Close()
}

// ensureOllama starts Ollama when settings use it and auto-manage is on.
// It reports whether Ollama is now available.
func (a *App) ensureOllama(ctx context.Context) bool {
	cfg := a.config()
	usesOllama := cfg.ChatProvider == "ollama" || cfg.EmbedProvider == "ollama"
	if !usesOllama || !cfg.ManageOllama {
		return false
	}
	return a.local.Ensure(ctx) == nil
}

func (a *App) config() settings.Settings {
	cfg, _ := a.settings.Load(context.Background())
	return cfg
}

// Bindings lists the API objects exposed to the frontend.
func (a *App) Bindings() []any {
	return []any{
		&NotesAPI{a}, &SearchAPI{a}, &TasksAPI{a}, &ScheduleAPI{a},
		&AgentAPI{a}, &SettingsAPI{a}, &InsightsAPI{a}, &LocalAPI{a}, &MediaAPI{a}, &DataAPI{a}, &SyncAPI{a}, &VaultAPI{a},
	}
}

func (a *App) deriveLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-a.derive:
			if _, plain, err := a.notes.Plain(ctx, id); err == nil {
				a.tasks.SyncNote(ctx, id, plain) // announces itself (OnChange)
			}
		}
	}
}

func (a *App) setEmbedding(cfg settings.Settings) {
	emb := providers.Embedding(cfg, a.secrets)
	a.embedding.Store(&emb)
}

func (a *App) emit(name string, data any) {
	if a.started.Load() {
		runtime.EventsEmit(a.ctx, name, data)
	}
}
