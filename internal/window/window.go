// Package window remembers where the app's window was: its size, position and
// whether it was maximised. It lives in its own file next to the database,
// not in settings, because it describes this computer's screens: it must not
// travel with a backup or a sync.
package window

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
)

// State is the window as it was last closed. Width and Height are zero when
// nothing was saved. The units are the platform's own: each reads back only
// what it wrote.
type State struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"` // the bounds are then those to un-maximise to
}

// Path is where the state for the database at dbPath is kept.
func Path(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "window.json")
}

// Load reads the saved state. A missing or damaged file is the zero State,
// which opens the window at its default size in the middle of the screen.
func Load(path string) State {
	var s State
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &s) != nil || s.Width <= 0 || s.Height <= 0 {
		return State{}
	}
	return s
}

// Save records the window as it is now. Call it while the window still exists.
func Save(ctx context.Context, path string) error {
	s, ok := capture(ctx, Load(path))
	if !ok {
		return nil
	}
	return write(path, s)
}

func write(path string, s State) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
