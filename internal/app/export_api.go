package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"thynote/internal/media"
	"thynote/internal/notes"
	"thynote/internal/pdf"
	"thynote/internal/transfer"
	"thynote/internal/vault"
)

// Exporting one note. The page (for PDF and web) is built by the frontend
// (features/export), which is what draws notes.

var exportKinds = map[string]runtime.FileFilter{
	"pdf":  {DisplayName: "PDF (*.pdf)", Pattern: "*.pdf"},
	"html": {DisplayName: "Web page (*.html)", Pattern: "*.html"},
	"md":   {DisplayName: "Markdown (*.md)", Pattern: "*.md"},
}

// CanPDF says whether this system can write a PDF without a print window.
func (d *DataAPI) CanPDF() bool { return pdf.Supported() }

// ExportNote asks where to save a note and writes it there as "pdf", "html"
// or "md". page is the whole document, for the first two. It returns where
// the file went, or "" if cancelled.
func (d *DataAPI) ExportNote(id, format, page string) (string, error) {
	kind, ok := exportKinds[format]
	if !ok {
		return "", fmt.Errorf("unknown format %q", format)
	}
	n, err := d.a.vault.Get(d.a.ctx, id)
	if err != nil {
		return "", err
	}
	if n.Locked && !n.Open {
		return "", vault.ErrClosed
	}
	path, err := runtime.SaveFileDialog(d.a.ctx, runtime.SaveDialogOptions{
		Title:           "Export note",
		DefaultFilename: transfer.FileName(n.Title) + "." + format,
		Filters:         []runtime.FileFilter{kind},
	})
	if err != nil || path == "" {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(path), "."+format) {
		path += "." + format
	}
	return path, d.a.writeNote(n, format, page, path)
}

func (a *App) writeNote(n notes.Note, format, page, path string) error {
	switch format {
	case "pdf":
		b, err := pdf.Render(a.ctx, []byte(page))
		if err != nil {
			return err
		}
		return os.WriteFile(path, b, 0o644)
	case "html":
		return os.WriteFile(path, []byte(page), 0o644)
	default:
		return transfer.ExportNote(n, path, a.openMedia)
	}
}

// openMedia reads a file a note shows, decrypting it if it's a locked note's.
func (a *App) openMedia(src string) (io.ReadCloser, error) {
	if vault.IsSealed(src) {
		return a.vault.OpenFile(a.ctx, src)
	}
	path, ok := a.media.Path(src)
	if !ok {
		return nil, os.ErrNotExist
	}
	return os.Open(path)
}

// OpenExported opens a file that was just exported in its default app.
func (d *DataAPI) OpenExported(path string) error {
	if _, ok := exportKinds[strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")]; !ok {
		return os.ErrNotExist
	}
	return media.OpenWithSystem(path)
}
