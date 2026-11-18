package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"thynote/internal/media"
	"thynote/internal/transfer"
)

// DataAPI moves the user's data in and out: backups, Markdown export and
// import. Every action starts from a native file dialog; cancelling it
// returns a zero result and no error.
type DataAPI struct{ a *App }

// DataStatus tells Settings what happened to the data at launch.
type DataStatus struct {
	Restored bool `json:"restored"` // a backup was swapped in at this launch
	Pending  bool `json:"pending"`  // a backup waits for the next launch
}

func (d *DataAPI) Status() DataStatus {
	return DataStatus{Restored: d.a.restored, Pending: transfer.PendingRestore(d.a.dbPath)}
}

// Backup saves everything (notes, folders, tasks, settings, media files)
// to one .zip. It reports where, or "" if cancelled.
func (d *DataAPI) Backup() (string, error) {
	path, err := runtime.SaveFileDialog(d.a.ctx, runtime.SaveDialogOptions{
		Title:           "Back up thynote",
		DefaultFilename: "thynote backup " + time.Now().Format("2006-01-02") + ".zip",
		Filters:         []runtime.FileFilter{{DisplayName: "thynote backup (*.zip)", Pattern: "*.zip"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if filepath.Ext(path) == "" {
		path += ".zip"
	}
	return path, transfer.Backup(d.a.ctx, d.a.db, d.mediaDir(), path)
}

// RestoreBackup checks a backup and stages it; it takes over at the next
// launch, and the current data is kept beside it. It reports when the
// backup was made, or "" if cancelled.
func (d *DataAPI) RestoreBackup() (string, error) {
	path, err := runtime.OpenFileDialog(d.a.ctx, runtime.OpenDialogOptions{
		Title:   "Restore a thynote backup",
		Filters: []runtime.FileFilter{{DisplayName: "thynote backup (*.zip)", Pattern: "*.zip"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	return transfer.StageRestore(path, filepath.Dir(d.a.dbPath))
}

// Restart relaunches thynote (to finish a restore).
func (d *DataAPI) Restart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		return err
	}
	runtime.Quit(d.a.ctx)
	return nil
}

// ExportMarkdown writes every note as Markdown into a new folder inside the
// one picked, then shows it.
func (d *DataAPI) ExportMarkdown() (transfer.Exported, error) {
	dir, err := runtime.OpenDirectoryDialog(d.a.ctx, runtime.OpenDialogOptions{Title: "Choose where to put the export"})
	if err != nil || dir == "" {
		return transfer.Exported{}, err
	}
	res, err := transfer.ExportMarkdown(d.a.ctx, d.a.notes, d.a.media, dir)
	if err == nil {
		media.OpenWithSystem(res.Dir)
	}
	return res, err
}

// ImportMarkdown reads a folder of .md and .txt files (an Obsidian vault
// works) into a new top-level folder.
func (d *DataAPI) ImportMarkdown() (transfer.Imported, error) {
	dir, err := runtime.OpenDirectoryDialog(d.a.ctx, runtime.OpenDialogOptions{Title: "Choose a folder of Markdown notes"})
	if err != nil || dir == "" {
		return transfer.Imported{}, err
	}
	res, err := transfer.ImportMarkdown(d.a.ctx, d.a.notes, d.a.media, dir)
	if res.Notes > 0 {
		d.a.emit("notes:changed", "")
	}
	return res, err
}

func (d *DataAPI) mediaDir() string { return filepath.Join(filepath.Dir(d.a.dbPath), "media") }
