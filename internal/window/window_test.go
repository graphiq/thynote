package window

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStateSurvivesARestart(t *testing.T) {
	path := Path(filepath.Join(t.TempDir(), "thynote.db"))
	want := State{X: -1200, Y: 40, Width: 900, Height: 700, Maximised: true} // left of the main screen
	if err := write(path, want); err != nil {
		t.Fatal(err)
	}
	if got := Load(path); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestUnusableStateMeansDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "window.json")
	if got := Load(path); got != (State{}) {
		t.Fatalf("missing file: got %+v", got)
	}
	for _, bad := range []string{"", "{", `{"x":5,"y":5}`, `{"width":-1,"height":300}`} {
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := Load(path); got != (State{}) {
			t.Errorf("%q: got %+v", bad, got)
		}
	}
}
