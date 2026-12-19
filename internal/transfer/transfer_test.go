package transfer

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thynote/internal/media"
	"thynote/internal/notes"
	"thynote/internal/store"
)

type world struct {
	dbPath string
	notes  *notes.Service
	media  *media.Store
	close  func()
}

func newWorld(t *testing.T, dir string) world {
	t.Helper()
	dbPath := filepath.Join(dir, "thynote.db")
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ms, err := media.New(filepath.Join(dir, "media"))
	if err != nil {
		t.Fatal(err)
	}
	return world{dbPath: dbPath, notes: notes.NewService(db), media: ms, close: func() { db.Close() }}
}

// One note as Markdown: its files go beside it, and a title that can't be a
// file name still gives one.
func TestExportNote(t *testing.T) {
	dir := t.TempDir()
	n := notes.Note{Title: "Lab 3: waves?", Body: `{"type":"doc","content":[
		{"type":"paragraph","content":[{"type":"text","text":"$x_{1}$ "},{"type":"text","text":"bold","marks":[{"type":"bold"}]}]},
		{"type":"media","attrs":{"src":"/sealed/ab12.png","name":"map.png"}},
		{"type":"media","attrs":{"src":"/media/gone.png","name":"gone.png"}}]}`}
	file := filepath.Join(dir, FileName(n.Title)+".md")
	err := ExportNote(n, file, func(src string) (io.ReadCloser, error) {
		if src == "/media/gone.png" {
			return nil, os.ErrNotExist
		}
		return io.NopCloser(strings.NewReader("picture")), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != "$x_{1}$ **bold**\n\n![map.png](attachments/ab12.png)\n\n![gone.png](attachment)\n" {
		t.Fatalf("%q %v", got, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "attachments", "ab12.png")); string(b) != "picture" {
		t.Fatalf("its file: %q", b)
	}
	if FileName(" ") != "Untitled" {
		t.Fatal("no title")
	}
}

// A backup restores into a fresh install: notes, folders and media files,
// with the previous database kept beside it.
func TestBackupAndRestore(t *testing.T) {
	ctx := context.Background()
	src := t.TempDir()
	w := newWorld(t, src)
	saved, _ := w.media.Save("map.png", bytes.NewReader([]byte("png bytes")))
	n, _ := w.notes.CreateFromText(ctx, "Trip", "pack the charger", "Personal")
	w.notes.Save(ctx, n.ID, "Trip", `{"type":"doc","content":[{"type":"media","attrs":{"src":"`+saved.Src+`","name":"map.png"}}]}`)

	zipPath := filepath.Join(t.TempDir(), "backup.zip")
	db, _ := store.Open(w.dbPath) // a second handle, as the app would have
	if err := Backup(ctx, db, src, zipPath); err != nil {
		t.Fatal(err)
	}
	db.Close()
	w.close()

	dst := t.TempDir()
	fresh := newWorld(t, dst)
	fresh.notes.CreateFromText(ctx, "Only on the new machine", "x", "")
	fresh.close()
	if _, err := StageRestore(zipPath, dst); err != nil {
		t.Fatal(err)
	}
	if !PendingRestore(fresh.dbPath) {
		t.Fatal("restore not staged")
	}
	applied, err := ApplyPendingRestore(fresh.dbPath)
	if err != nil || !applied {
		t.Fatalf("apply: %v %v", applied, err)
	}
	after := newWorld(t, dst)
	defer after.close()
	got, err := after.notes.Get(ctx, n.ID)
	if err != nil || got.Folder != "Personal" || !strings.Contains(got.Body, saved.Src) {
		t.Fatalf("restored note: %+v %v", got, err)
	}
	if p, ok := after.media.Path(saved.Src); !ok {
		t.Fatal("media path")
	} else if b, err := os.ReadFile(p); err != nil || string(b) != "png bytes" {
		t.Fatalf("media file not restored: %v", err)
	}
	kept, _ := filepath.Glob(filepath.Join(dst, "thynote.db.before-restore-*"))
	if len(kept) == 0 {
		t.Fatal("the database that was replaced wasn't kept")
	}
	if PendingRestore(after.dbPath) {
		t.Fatal("staging folder left behind")
	}
}

// Anything that isn't a thynote backup is refused, and a backup can only
// write the database and content-addressed media files.
func TestStageRestoreRefusesOtherFiles(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "notes.zip")
	writeZip(t, plain, map[string]string{"readme.txt": "hi"})
	if _, err := StageRestore(plain, dir); err == nil {
		t.Fatal("a random zip was accepted")
	}
	evil := filepath.Join(dir, "evil.zip")
	writeZip(t, evil, map[string]string{
		manifest:           `{"app":"thynote"}`,
		dbEntry:            "SQLite format 3\x00 rest",
		"../escape.txt":    "nope",
		"media/../../x.sh": "nope",
		"media/not-a-hash": "nope",
		"locked/plain.txt": "nope",
		"locked/../../y":   "nope",
	})
	if _, err := StageRestore(evil, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.txt")); err == nil {
		t.Fatal("a zip entry escaped the data folder")
	}
	entries, _ := os.ReadDir(filepath.Join(dir, pendingDir, "media"))
	if len(entries) != 0 {
		t.Fatalf("unexpected media written: %v", entries)
	}
}

func writeZip(t *testing.T, p string, files map[string]string) {
	t.Helper()
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	f.Close()
}

// Export writes folders and attachments other apps can open; importing
// the export brings the notes and their images back.
func TestExportThenImport(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t, t.TempDir())
	defer w.close()
	img, _ := w.media.Save("cat.png", bytes.NewReader([]byte("cat")))
	n, _ := w.notes.CreateFromText(ctx, "Lecture 4: heaps", "x", "School/Data Structures")
	w.notes.Save(ctx, n.ID, "Lecture 4: heaps", `{"type":"doc","content":[`+
		`{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Heaps"}]},`+
		`{"type":"paragraph","content":[{"type":"text","text":"The smallest key is on top."}]},`+
		`{"type":"media","attrs":{"src":"`+img.Src+`","name":"cat.png","kind":"image"}}]}`)
	w.notes.CreateFromText(ctx, "Inbox", "- milk\n- eggs", "")

	out := t.TempDir()
	res, err := ExportMarkdown(ctx, w.notes, w.media, out)
	if err != nil || res.Notes != 2 || res.Files != 1 {
		t.Fatalf("export: %+v %v", res, err)
	}
	md, err := os.ReadFile(filepath.Join(res.Dir, "School", "Data Structures", "Lecture 4- heaps.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(md), "## Heaps") || !strings.Contains(string(md), "](../../attachments/") {
		t.Fatalf("exported markdown:\n%s", md)
	}

	w2 := newWorld(t, t.TempDir())
	defer w2.close()
	imp, err := ImportMarkdown(ctx, w2.notes, w2.media, res.Dir)
	if err != nil || imp.Notes != 2 || imp.Files != 1 {
		t.Fatalf("import: %+v %v", imp, err)
	}
	notesIn, _ := w2.notes.InFolder(ctx, imp.Folder+"/School/Data Structures")
	if len(notesIn) != 1 {
		t.Fatalf("imported folder: %+v", notesIn)
	}
	got, _ := w2.notes.Get(ctx, notesIn[0].ID)
	if !strings.Contains(got.Body, `"type":"media"`) || !strings.Contains(got.Plain, "smallest key") {
		t.Fatalf("imported note lost its image or text: %s", got.Body)
	}
}

// Import reads only under the chosen folder: a note pointing at a file
// outside it gets a text line, not the file.
func TestImportStaysInsideTheFolder(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t, t.TempDir())
	defer w.close()
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret.png"), []byte("secret"), 0o644)
	vault := t.TempDir()
	os.MkdirAll(filepath.Join(vault, ".obsidian"), 0o755)
	os.WriteFile(filepath.Join(vault, ".obsidian", "config.md"), []byte("# not a note"), 0o644)
	rel, _ := filepath.Rel(vault, filepath.Join(outside, "secret.png"))
	os.WriteFile(filepath.Join(vault, "Note.md"), []byte("# Title here\nbody\n\n![x]("+filepath.ToSlash(rel)+")\n"), 0o644)

	res, err := ImportMarkdown(ctx, w.notes, w.media, vault)
	if err != nil || res.Notes != 1 || res.Files != 0 {
		t.Fatalf("import: %+v %v", res, err)
	}
	list, _ := w.notes.InFolder(ctx, res.Folder)
	if len(list) != 1 || list[0].Title != "Title here" {
		t.Fatalf("imported: %+v", list)
	}
}
