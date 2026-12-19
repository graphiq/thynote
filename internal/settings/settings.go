// Package settings persists user preferences. Secrets never live here; see
// package secrets.
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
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
	LocalThinking  bool   `json:"localThinking"`  // let local reasoning models think first: smarter on hard asks, much slower
	LocalContext   int    `json:"localContext"`   // context window for local chat, tokens: 4096 | 8192 | 16384

	// Typography. Fonts are CSS family names: a preset or any installed font.
	NoteFont string `json:"noteFont"`
	UIFont   string `json:"uiFont"`
	CodeFont string `json:"codeFont"` // code blocks and inline code
	NoteSize int    `json:"noteSize"` // px

	Spellcheck bool    `json:"spellcheck"` // underline misspelled words in notes (never in code)
	Scrollbars string  `json:"scrollbars"` // the app's scrollbar: hidden | scrolling (while scrolling or near the edge) | always
	FormatBar  bool    `json:"formatBar"`  // the toolbar over selected text (formatting and Ask)
	Zoom       float64 `json:"zoom"`       // page zoom (Ctrl +/−/0), applied by the frontend

	// VaultMinutes is how long locked notes stay unlocked with nobody using
	// the app; 0 = until thynote is closed.
	VaultMinutes int `json:"vaultMinutes"`

	// Theme is a built-in theme id (frontend/src/lib/theme.ts) or the id of
	// one of Themes, the user's own.
	Theme  string  `json:"theme"`
	Themes []Theme `json:"themes"`
}

// Theme is a user-made theme: three colours, everything else is derived.
type Theme struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Bg     string `json:"bg"`
	Text   string `json:"text"`
	Accent string `json:"accent"`
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// maxThemes keeps a runaway import from bloating settings.
const maxThemes = 40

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
		LocalThinking:  false, // in the assistant evals, thinking was ~10x slower and timed out more
		LocalContext:   8192,  // Ollama's 4096 default overflows with one long note
		NoteFont:       "rounded",
		UIFont:         "rounded",
		CodeFont:       "cascadia",
		NoteSize:       15,
		Spellcheck:     true,
		Scrollbars:     "scrolling",
		FormatBar:      true,
		VaultMinutes:   10,
		Zoom:           1,
		Theme:          "noir-rose",
	}
}

var (
	keepAlives      = map[string]bool{"1m": true, "5m": true, "30m": true, "forever": true}
	selectionModels = map[string]bool{"assistant": true, "local": true}
	smartTaskModes  = map[string]bool{"off": true, "local": true, "assistant": true}
	vaultMinutes    = map[int]bool{0: true, 1: true, 5: true, 10: true, 30: true, 60: true}
	scrollbarModes  = map[string]bool{"hidden": true, "scrolling": true, "always": true}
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
	if s.LocalContext != 4096 && s.LocalContext != 8192 && s.LocalContext != 16384 {
		s.LocalContext = d.LocalContext
	}
	if !smartTaskModes[s.SmartTasks] {
		s.SmartTasks = d.SmartTasks
	}
	if !scrollbarModes[s.Scrollbars] {
		s.Scrollbars = d.Scrollbars
	}
	if !vaultMinutes[s.VaultMinutes] {
		s.VaultMinutes = d.VaultMinutes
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
	if s.CodeFont == "" {
		s.CodeFont = d.CodeFont
	}
	if s.Theme == "" {
		s.Theme = d.Theme
	}
	themes := make([]Theme, 0, len(s.Themes))
	for _, t := range s.Themes {
		if t.ID == "" || !hexColor.MatchString(t.Bg) || !hexColor.MatchString(t.Text) || !hexColor.MatchString(t.Accent) {
			continue // a broken theme is dropped, not fatal
		}
		if t.Name == "" {
			t.Name = "My theme"
		}
		themes = append(themes, t)
	}
	if len(themes) > maxThemes {
		themes = themes[:maxThemes]
	}
	s.Themes = themes
	if s.Zoom < 0.3 || s.Zoom > 3 {
		s.Zoom = d.Zoom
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

// presetBackgrounds mirrors the built-in themes' backgrounds in
// frontend/src/lib/theme.ts, so the window opens in the right colour
// before the page has loaded (no flash).
var presetBackgrounds = map[string]string{
	"noir-rose": "#0b090a",
	"graphite":  "#0d0e10",
	"midnight":  "#0a0d14",
	"moss":      "#0b0d0b",
	"ember":     "#0e0a08",
	"paper":     "#f6f2ef",
}

// Background is the active theme's background colour as RGB, and whether
// it is a light theme (for the window's title bar).
func (s Settings) Background() (r, g, b uint8, light bool) {
	hex := presetBackgrounds["noir-rose"]
	if bg, ok := presetBackgrounds[s.Theme]; ok {
		hex = bg
	}
	for _, t := range s.Themes {
		if t.ID == s.Theme && hexColor.MatchString(t.Bg) {
			hex = t.Bg
		}
	}
	n, _ := strconv.ParseUint(hex[1:], 16, 32)
	r, g, b = uint8(n>>16), uint8(n>>8), uint8(n)
	// Same rule as the frontend's isLight, approximated with perceived brightness.
	light = 0.2126*float64(r)+0.7152*float64(g)+0.0722*float64(b) > 160
	return r, g, b, light
}
