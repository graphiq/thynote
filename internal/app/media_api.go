package app

import (
	"net/http"
	"os"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"thynote/internal/media"
)

// MediaMiddleware puts /media in front of the asset server (in dev too,
// where the frontend dev server would otherwise answer first). Uploads
// stream over HTTP, not the JSON bridge. See media.Store.Handler.
func (a *App) MediaMiddleware(next http.Handler) http.Handler { return a.media.Handler(next) }

type MediaAPI struct{ a *App }

// Pick asks for files and stores them; nil means cancelled.
func (m *MediaAPI) Pick() ([]media.Saved, error) {
	paths, err := runtime.OpenMultipleFilesDialog(m.a.ctx, runtime.OpenDialogOptions{Title: "Add to note"})
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	var out []media.Saved
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			return out, err
		}
		saved, err := m.a.media.Save(p, f)
		f.Close()
		if err != nil {
			return out, err
		}
		out = append(out, saved)
	}
	return out, nil
}

// Open opens a stored file with the system's default app.
func (m *MediaAPI) Open(src string) error {
	path, ok := m.a.media.Path(src)
	if !ok {
		return os.ErrNotExist
	}
	return media.OpenWithSystem(path)
}
