package app

import (
	"time"

	"thynote/internal/notes"
	"thynote/internal/schedule"
	"thynote/internal/telemetry"
)

type NotesAPI struct{ a *App }

// Created tells the UI where a new note landed and why.
type Created struct {
	Note    notes.Note        `json:"note"`
	FiledBy *schedule.Context `json:"filedBy"` // nil when not auto-filed
	// NewFolder is the top-most folder created to file this note ("" if it
	// all existed), so undoing the filing can remove it again.
	NewFolder string `json:"newFolder"`
}

// Create makes a note and files it under whatever the user is doing now.
func (n *NotesAPI) Create() (Created, error) {
	a := n.a
	active, _ := a.schedule.Active(a.ctx) // context is a nicety; never block creation on it
	folder, label := "", ""
	if active != nil {
		folder, label = active.Folder, active.Title
	}
	newFolder := a.notes.FirstMissingFolder(a.ctx, folder)
	note, err := a.notes.Create(a.ctx, folder, label)
	if err != nil {
		return Created{}, err
	}
	a.rec.Record(telemetry.NoteCreated, 1, nil)
	if active != nil {
		a.rec.Record(telemetry.ContextFiled, 1, map[string]string{"source": active.Source})
	}
	return Created{Note: note, FiledBy: active, NewFolder: newFolder}, nil
}

// CreateIn makes a note directly in a folder, e.g. from the library.
func (n *NotesAPI) CreateIn(folder string) (notes.Note, error) {
	note, err := n.a.notes.Create(n.a.ctx, folder, "")
	if err == nil {
		n.a.rec.Record(telemetry.NoteCreated, 1, nil)
	}
	return note, err
}

func (n *NotesAPI) Get(id string) (notes.Note, error) {
	return n.a.vault.Get(n.a.ctx, id)
}

// Save returns the note's updated timestamp.
func (n *NotesAPI) Save(id, title, body string) (int64, error) {
	start := time.Now()
	at, err := n.a.vault.Save(n.a.ctx, id, title, body)
	if err == nil {
		n.a.rec.Since(telemetry.NoteSaveMs, start, nil)
	}
	return at, err
}

func (n *NotesAPI) Recent(limit int) ([]notes.Summary, error) {
	return n.a.notes.Recent(n.a.ctx, limit)
}

func (n *NotesAPI) Delete(id string) error  { return n.a.notes.Delete(n.a.ctx, id) }
func (n *NotesAPI) Restore(id string) error { return n.a.notes.Restore(n.a.ctx, id) }

// Trash lists deleted notes, most recently deleted first. They're removed
// for good TrashDays after deletion.
func (n *NotesAPI) Trash() ([]notes.Trashed, error) { return n.a.notes.Trash(n.a.ctx, 1000) }

// TrashDays is how many days a deleted note stays in the trash.
func (n *NotesAPI) TrashDays() int { return notes.TrashDays }

// TrashedText is a deleted note's text, shown read-only so it can be
// checked before it's restored.
func (n *NotesAPI) TrashedText(id string) (string, error) {
	note, err := n.a.vault.GetTrashed(n.a.ctx, id)
	if note.Locked && !note.Open {
		return "This note is locked. Unlock your locked notes to read it.", err
	}
	return note.Plain, err
}

// DeleteForever removes one note from the trash; it can't be undone.
func (n *NotesAPI) DeleteForever(id string) error { return n.a.notes.DeleteForever(n.a.ctx, id) }

// EmptyTrash removes every deleted note for good.
func (n *NotesAPI) EmptyTrash() (int, error) { return n.a.notes.EmptyTrash(n.a.ctx) }

func (n *NotesAPI) Move(id, folder string) error {
	return n.a.notes.Move(n.a.ctx, id, folder)
}

// InFolder lists a folder's notes; "" lists unfiled ones.
func (n *NotesAPI) InFolder(folder string) ([]notes.Summary, error) {
	return n.a.notes.InFolder(n.a.ctx, folder)
}

// CreateFolder makes an empty folder (a no-op if it already exists).
func (n *NotesAPI) CreateFolder(name string) error {
	return n.a.notes.CreateFolder(n.a.ctx, name)
}

func (n *NotesAPI) RenameFolder(from, to string) error {
	if err := n.a.notes.RenameFolder(n.a.ctx, from, to); err != nil {
		return err
	}
	return n.a.schedule.RenameFolder(n.a.ctx, from, to)
}

func (n *NotesAPI) DeleteFolder(name string) error {
	return n.a.notes.DeleteFolder(n.a.ctx, name)
}

// DeleteFolderAndNotes also moves every note in the folder to the trash. What
// it returns undoes it, with RestoreFolder.
func (n *NotesAPI) DeleteFolderAndNotes(name string) (notes.DeletedFolder, error) {
	return n.a.notes.DeleteFolderAndNotes(n.a.ctx, name)
}

func (n *NotesAPI) RestoreFolder(gone notes.DeletedFolder) error {
	return n.a.notes.RestoreFolder(n.a.ctx, gone)
}

func (n *NotesAPI) Folders() ([]notes.Folder, error) {
	return n.a.notes.Folders(n.a.ctx)
}

// SetIcon sets a note's icon (a name from the app's icon set; "" = default).
func (n *NotesAPI) SetIcon(id, icon string) error { return n.a.notes.SetIcon(n.a.ctx, id, icon) }

// SetFolderColor overrides a folder's automatic colour ("" = automatic).
func (n *NotesAPI) SetFolderColor(path, color string) error {
	return n.a.notes.SetFolderColor(n.a.ctx, path, color)
}

// Versions lists a note's kept versions, newest first.
func (n *NotesAPI) Versions(id string) ([]notes.Version, error) {
	return n.a.vault.Versions(n.a.ctx, id)
}

// VersionText is a version's text, for its read-only preview.
func (n *NotesAPI) VersionText(id, versionID string) (string, error) {
	v, err := n.a.vault.GetVersion(n.a.ctx, id, versionID)
	return notes.PlainText(v.Body), err
}

// RestoreVersion puts a version back; the current state becomes a version
// itself, so this can be undone the same way.
func (n *NotesAPI) RestoreVersion(id, versionID string) error {
	return n.a.vault.RestoreVersion(n.a.ctx, id, versionID)
}

// Backlinks lists the notes that @mention this one.
func (n *NotesAPI) Backlinks(id string) ([]notes.Link, error) {
	return n.a.notes.Backlinks(n.a.ctx, id)
}
