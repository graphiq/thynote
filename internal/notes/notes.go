// Package notes is the core domain: notes and the flat folders they live in.
package notes

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

var ErrNotFound = errors.New("note not found")

// ErrLocked: the note is locked (internal/vault), so its text can't be changed
// here. The database enforces it (migration 007).
var ErrLocked = errors.New("this note is locked")

// LockedTitle stands in for a locked note's title, which is encrypted.
const LockedTitle = "Locked note"

type Note struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Plain     string `json:"-"`
	Folder    string `json:"folder"`
	Context   string `json:"context"`
	Icon      string `json:"icon"` // "" = the default note icon
	Locked    bool   `json:"locked"`
	Open      bool   `json:"open"` // locked, but unlocked for now: the text is here (internal/vault)
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

// Summary is the lightweight shape used in lists.
type Summary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Folder    string `json:"folder"`
	Snippet   string `json:"snippet"`
	Icon      string `json:"icon"`
	Locked    bool   `json:"locked"`
	UpdatedAt int64  `json:"updatedAt"`
}

type Folder struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Color string `json:"color"` // "" = automatic (by depth)
}

// Change is broadcast after any write so derived data (search index,
// tasks) can follow without the notes package knowing about them.
type Change struct {
	NoteID  string
	Deleted bool
	// Imported notes are new to thynote but not newly written: work meant
	// for fresh writing (smarter task extraction, which may use a cloud
	// model) skips them.
	Imported bool
	// Synced notes came from another of the user's computers, which already
	// did that work.
	Synced bool
}

type Service struct {
	db  *sql.DB
	now func() time.Time

	justSynced sync.Map // note id → text just arrived from another computer

	mu        sync.RWMutex
	listeners []func(Change)
	folderFns []func()
}

// OnFolders registers a listener for changes to folders themselves (made,
// renamed, deleted), which change no note. The file tree follows them.
func (s *Service) OnFolders(fn func()) {
	s.mu.Lock()
	s.folderFns = append(s.folderFns, fn)
	s.mu.Unlock()
}

func (s *Service) foldersChanged() {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, fn := range s.folderFns {
		fn()
	}
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db, now: time.Now}
}

// OnChange registers a listener. Listeners must be fast or hand work off;
// they run on the writer's goroutine.
func (s *Service) OnChange(fn func(Change)) {
	s.mu.Lock()
	s.listeners = append(s.listeners, fn)
	s.mu.Unlock()
}

func (s *Service) emit(c Change) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, fn := range s.listeners {
		fn(c)
	}
}

const noteCols = `n.id, n.title, n.body, n.plain, COALESCE(f.name, ''), n.context, n.icon, n.created_at, n.updated_at, ` + isLocked
const isLocked = `EXISTS (SELECT 1 FROM locked_notes l WHERE l.note_id = n.id)`
const noteFrom = ` FROM notes n LEFT JOIN folders f ON f.id = n.folder_id `

func scanNote(row interface{ Scan(...any) error }) (Note, error) {
	var n Note
	err := row.Scan(&n.ID, &n.Title, &n.Body, &n.Plain, &n.Folder, &n.Context, &n.Icon, &n.CreatedAt, &n.UpdatedAt, &n.Locked)
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	if n.Locked {
		n.Title = LockedTitle
	}
	return n, err
}

// Create makes an empty note, already filed if a folder is given.
func (s *Service) Create(ctx context.Context, folder, contextLabel string) (Note, error) {
	return s.insert(ctx, "", "", folder, contextLabel)
}

// CreateFromText creates a note from markdown-ish text (agent writes).
func (s *Service) CreateFromText(ctx context.Context, title, text, folder string) (Note, error) {
	return s.insert(ctx, title, DocFromText(text), folder, "")
}

func (s *Service) insert(ctx context.Context, title, body, folder, contextLabel string) (Note, error) {
	return s.insertAs(ctx, title, body, folder, contextLabel, false)
}

func (s *Service) insertAs(ctx context.Context, title, body, folder, contextLabel string, imported bool) (Note, error) {
	folderID, err := ensureFolder(ctx, s.db, s.now(), folder)
	if err != nil {
		return Note{}, err
	}
	now := s.now().UnixMilli()
	id := uuid.Must(uuid.NewV7()).String()
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO notes (id, title, body, plain, folder_id, context, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, title, body, PlainText(body), folderID, contextLabel, now, now)
	if err != nil {
		return Note{}, err
	}
	s.emit(Change{NoteID: id, Imported: imported})
	return s.Get(ctx, id)
}

func (s *Service) Get(ctx context.Context, id string) (Note, error) {
	return scanNote(s.db.QueryRowContext(ctx, `SELECT `+noteCols+noteFrom+`WHERE n.id = ? AND n.deleted_at IS NULL`, id))
}

// Save persists the editor state. It is a no-op when nothing changed so
// redundant autosaves never touch the index.
func (s *Service) Save(ctx context.Context, id, title, body string) (int64, error) {
	return s.save(ctx, id, title, body, true)
}

// save writes the note; with version, the previous state is kept first
// when it's due (versions.go).
func (s *Service) save(ctx context.Context, id, title, body string, version bool) (int64, error) {
	if version {
		reason := reasonOf(ctx)
		if reason == "" {
			reason = ReasonEdit
		}
		if err := s.keepVersion(ctx, id, title, body, reason); err != nil {
			return 0, err
		}
	}
	now := s.now().UnixMilli()
	res, err := s.db.ExecContext(ctx,
		`UPDATE notes SET title = ?, body = ?, plain = ?, updated_at = ?
		 WHERE id = ? AND deleted_at IS NULL AND (title != ? OR body != ?)`,
		title, body, PlainText(body), now, id, title, body)
	if err != nil {
		if strings.Contains(err.Error(), ErrLocked.Error()) {
			return 0, ErrLocked
		}
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var updated int64
		if err := s.db.QueryRowContext(ctx, `SELECT updated_at FROM notes WHERE id = ? AND deleted_at IS NULL`, id).Scan(&updated); err != nil {
			return 0, ErrNotFound
		}
		return updated, nil
	}
	s.emit(Change{NoteID: id})
	return now, nil
}

// Append adds text to the end of a note (agent writes).
func (s *Service) Recent(ctx context.Context, limit int) ([]Summary, error) {
	return s.summaries(ctx, `WHERE n.deleted_at IS NULL ORDER BY n.updated_at DESC LIMIT ?`, limit)
}

// InFolder lists a folder's notes, newest first. "" lists unfiled notes.
func (s *Service) InFolder(ctx context.Context, folder string) ([]Summary, error) {
	if folder = CleanPath(folder); folder == "" {
		return s.summaries(ctx, `WHERE n.deleted_at IS NULL AND n.folder_id IS NULL ORDER BY n.updated_at DESC`)
	}
	return s.summaries(ctx, `WHERE n.deleted_at IS NULL AND f.name = ? ORDER BY n.updated_at DESC`, folder)
}

func (s *Service) summaries(ctx context.Context, where string, args ...any) ([]Summary, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT n.id, n.title, COALESCE(f.name, ''), substr(n.plain, 1, 160), n.icon, n.updated_at, `+isLocked+noteFrom+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Summary
	for rows.Next() {
		var sm Summary
		if err := rows.Scan(&sm.ID, &sm.Title, &sm.Folder, &sm.Snippet, &sm.Icon, &sm.UpdatedAt, &sm.Locked); err != nil {
			return nil, err
		}
		if sm.Locked {
			sm.Title = LockedTitle
		}
		sm.Snippet = previewLine(sm.Snippet)
		out = append(out, sm)
	}
	return out, rows.Err()
}

// Delete is soft; Restore undoes it.
func (s *Service) Delete(ctx context.Context, id string) error {
	return s.setDeleted(ctx, id, s.now().UnixMilli())
}

func (s *Service) Restore(ctx context.Context, id string) error {
	return s.setDeleted(ctx, id, nil)
}

func (s *Service) setDeleted(ctx context.Context, id string, at any) error {
	res, err := s.db.ExecContext(ctx, `UPDATE notes SET deleted_at = ? WHERE id = ?`, at, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.emit(Change{NoteID: id, Deleted: at != nil})
	return nil
}

// Move files a note under a folder name ("" = unfiled).
func (s *Service) Move(ctx context.Context, id, folder string) error {
	folderID, err := ensureFolder(ctx, s.db, s.now(), folder)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE notes SET folder_id = ? WHERE id = ? AND deleted_at IS NULL`, folderID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.emit(Change{NoteID: id}) // lists follow; derived data sees unchanged content and skips
	return nil
}

// Plain returns id → plain text for the given notes, used by the indexer.
func (s *Service) Plain(ctx context.Context, id string) (title, plain string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT title, plain FROM notes WHERE id = ? AND deleted_at IS NULL`, id).Scan(&title, &plain)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return
}

// Changed announces a change made to a note elsewhere (internal/vault), so
// lists and derived data follow.
func (s *Service) Changed(id string) { s.emit(Change{NoteID: id}) }

// AllIDs lists every live note with text to read, so not locked ones. Used
// for full reindexing and for exporting.
func (s *Service) AllIDs(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT n.id FROM notes n WHERE n.deleted_at IS NULL AND NOT `+isLocked)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// LockedCount is how many live notes AllIDs leaves out.
func (s *Service) LockedCount(ctx context.Context) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM notes n WHERE n.deleted_at IS NULL AND `+isLocked).Scan(&n)
	return n, err
}

// previewLine turns the start of a note into one line for lists, keeping
// line breaks visible as " · " ("Packing · warm jacket · power bank").
func previewLine(s string) string {
	var parts []string
	for _, line := range strings.Split(s, "\n") {
		if line = oneLine(line); line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, " · ")
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// SetIcon sets a note's icon ("" restores the default). It doesn't touch
// updated_at: choosing an icon isn't an edit of the content.
func (s *Service) SetIcon(ctx context.Context, id, icon string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE notes SET icon = ? WHERE id = ? AND deleted_at IS NULL`, icon, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.emit(Change{NoteID: id})
	return nil
}
