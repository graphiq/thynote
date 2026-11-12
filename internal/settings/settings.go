// Package settings persists user preferences. Secrets never live here; see
// package secrets.
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

type Settings struct {
	ChatProvider  string `json:"chatProvider"` // ollama | gemini | groq
	ChatModel     string `json:"chatModel"`
	EmbedProvider string `json:"embedProvider"` // off | ollama | gemini
	EmbedModel    string `json:"embedModel"`
	OllamaURL     string `json:"ollamaUrl"`

	MaxSteps   int `json:"maxSteps"`   // agent tool-use steps per request
	TimeoutSec int `json:"timeoutSec"` // wall clock per agent request

	DayFirstDates bool `json:"dayFirstDates"` // 03/04 = 3 April
	LocalMetrics  bool `json:"localMetrics"`  // record usage/perf locally

	// Local models.
	KeepAlive    string `json:"keepAlive"`    // how long Ollama keeps a model in memory: 1m | 5m | 30m | forever
	ManageOllama bool   `json:"manageOllama"` // start Ollama when needed, stop it on exit if we started it

	// Smart features. Each states its own trade-off in Settings.
	SuggestFolders bool   `json:"suggestFolders"` // offer a folder from what a note is about (local vectors, no tokens)
	SelectionModel string `json:"selectionModel"` // "ask about a selection": assistant | local
	SmartTasks     string `json:"smartTasks"`     // model-assisted task extraction: off | local | assistant
	LocalModel     string `json:"localModel"`     // the Ollama model "local" smart features use

	// Typography. Fonts are CSS family names: a preset or any installed font.
	NoteFont string `json:"noteFont"`
	UIFont   string `json:"uiFont"`
	NoteSize int    `json:"noteSize"` // px

	Spellcheck bool `json:"spellcheck"` // underline misspelled words in notes (never in code)
}

// Defaults are private by default: local models, local embeddings.
func Defaults() Settings {
	return Settings{
		ChatProvider:   "ollama",
		ChatModel:      "llama3.2",
		EmbedProvider:  "ollama",
		EmbedModel:     "nomic-embed-text",
		OllamaURL:      "http://localhost:11434",
		MaxSteps:       8,
		TimeoutSec:     90,
		DayFirstDates:  true,
		LocalMetrics:   true,
		KeepAlive:      "5m",
		ManageOllama:   true,
		SuggestFolders: true,
		SelectionModel: "assistant",
		SmartTasks:     "off", // it reads notes in the background, so it's opt-in
		LocalModel:     "llama3.2",
		NoteFont:       "rounded",
		UIFont:         "rounded",
		NoteSize:       15,
		Spellcheck:     true,
	}
}

var (
	keepAlives      = map[string]bool{"1m": true, "5m": true, "30m": true, "forever": true}
	selectionModels = map[string]bool{"assistant": true, "local": true}
	smartTaskModes  = map[string]bool{"off": true, "local": true, "assistant": true}
)

// normalize clamps values into safe ranges so a bad edit can't disable
// the agent's limits.
func (s Settings) normalize() Settings {
	d := Defaults()
	if s.ChatProvider == "" {
		s.ChatProvider, s.ChatModel = d.ChatProvider, d.ChatModel
	}
	if s.EmbedProvider == "" {
		s.EmbedProvider = d.EmbedProvider
	}
	if s.OllamaURL == "" {
		s.OllamaURL = d.OllamaURL
	}
	if !keepAlives[s.KeepAlive] {
		s.KeepAlive = d.KeepAlive
	}
	if !selectionModels[s.SelectionModel] {
		s.SelectionModel = d.SelectionModel
	}
	if !smartTaskModes[s.SmartTasks] {
		s.SmartTasks = d.SmartTasks
	}
	if s.LocalModel == "" {
		s.LocalModel = d.LocalModel
	}
	if s.NoteFont == "" {
		s.NoteFont = d.NoteFont
	}
	if s.UIFont == "" {
		s.UIFont = d.UIFont
	}
	s.NoteSize = clamp(s.NoteSize, 12, 24, d.NoteSize)
	s.MaxSteps = clamp(s.MaxSteps, 1, 20, d.MaxSteps)
	s.TimeoutSec = clamp(s.TimeoutSec, 10, 600, d.TimeoutSec)
	return s
}

func clamp(v, lo, hi, def int) int {
	if v == 0 {
		return def
	}
	return max(lo, min(hi, v))
}

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

const key = "app"

func (st *Store) Load(ctx context.Context) (Settings, error) {
	var raw string
	err := st.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Defaults(), nil
	}
	if err != nil {
		return Defaults(), err
	}
	s := Defaults()
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return Defaults(), nil // corrupt settings shouldn't brick the app
	}
	return s.normalize(), nil
}

func (st *Store) Save(ctx context.Context, s Settings) (Settings, error) {
	s = s.normalize()
	raw, err := json.Marshal(s)
	if err != nil {
		return s, err
	}
	_, err = st.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, string(raw))
	return s, err
}
