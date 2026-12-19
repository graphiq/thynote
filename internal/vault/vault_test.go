package vault

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"thynote/internal/media"
	"thynote/internal/notes"
	"thynote/internal/store"
	"thynote/internal/tasks"
	"thynote/internal/transfer"
)

var bg = context.Background()

const password = "correct horse"

type fixture struct {
	*Vault
	t        *testing.T
	root     string
	recovery string
	clock    time.Time
}

func newVault(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	db, err := store.Open(filepath.Join(root, "thynote.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, err := media.New(filepath.Join(root, "media"))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, root: root, clock: time.Now()}
	f.Vault = f.openAgain(db, ms)
	if f.recovery, err = f.Create(bg, password); err != nil {
		t.Fatal(err)
	}
	return f
}

// openAgain is the vault as the next start of the app finds it.
func (f *fixture) openAgain(db *sql.DB, ms *media.Store) *Vault {
	v, err := New(db, notes.NewService(db), ms, f.root)
	must(f.t, err)
	v.cost = cost{time: 1, memory: 64, threads: 1} // the real one takes a while, on purpose
	v.now = func() time.Time { return f.clock }
	return v
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func para(text string) string {
	return fmt.Sprintf(`{"type":"paragraph","content":[{"type":"text","text":%q}]}`, text)
}
func pic(src string) string {
	return fmt.Sprintf(`{"type":"media","attrs":{"src":%q,"kind":"image","name":"pic.png","size":1}}`, src)
}
func mention(id, label string) string {
	return fmt.Sprintf(`{"type":"paragraph","content":[{"type":"mention","attrs":{"id":%q,"label":%q}}]}`, id, label)
}
func doc(blocks ...string) string {
	return `{"type":"doc","content":[` + strings.Join(blocks, ",") + `]}`
}

func (f *fixture) note(title, body string) string {
	f.t.Helper()
	n, err := f.notes.Create(bg, "", "")
	must(f.t, err)
	_, err = f.Save(bg, n.ID, title, body)
	must(f.t, err)
	return n.ID
}

func (f *fixture) file(content []byte) string {
	f.t.Helper()
	s, err := f.media.Save("pic.png", bytes.NewReader(content))
	must(f.t, err)
	return s.Src
}

func (f *fixture) lock(id string) {
	f.t.Helper()
	_, err := f.Lock(bg, id)
	must(f.t, err)
}

func (f *fixture) get(url string) (int, []byte) {
	w := httptest.NewRecorder()
	f.Handler(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest("GET", url, nil))
	return w.Code, w.Body.Bytes()
}

func (f *fixture) count(query string, args ...any) (n int) {
	f.t.Helper()
	must(f.t, f.db.QueryRowContext(bg, query, args...).Scan(&n))
	return n
}

// find lists the files under thynote's folder that contain any of these.
func (f *fixture) find(what ...[]byte) (found []string) {
	f.t.Helper()
	must(f.t, filepath.WalkDir(f.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for i, w := range what {
			if bytes.Contains(b, w) {
				found = append(found, fmt.Sprintf("%s (secret %d)", filepath.Base(p), i))
			}
		}
		return nil
	}))
	return found
}

// The point of it all: lock a note whose words have been everywhere the app
// puts words, then look for them in every file it keeps.
func TestNothingOfALockedNoteIsLeftOnDisk(t *testing.T) {
	f := newVault(t)
	image := []byte("PNG-ish zanzibar pixels " + strings.Repeat("x", 5000))
	oldImage := []byte("PNG-ish old mauritius pixels")
	const title, phrase, earlier = "Quixotic ledger", "the marzipan vault combination is seven", "before that the obsidian key was nine"
	id := f.note(title, doc(para(earlier), pic(f.file(oldImage))))
	f.clock = f.clock.Add(time.Hour)
	_, err := f.Save(bg, id, title, doc(para(phrase), pic(f.file(image))))
	must(t, err)
	if n := f.count(`SELECT COUNT(*) FROM note_versions WHERE note_id = ?`, id); n != 1 {
		t.Fatalf("want a kept version to lock, got %d", n)
	}
	var packed []byte
	must(t, f.db.QueryRow(`SELECT body FROM note_versions WHERE note_id = ?`, id).Scan(&packed))
	other := f.note("Diary", doc(mention(id, title)))
	f.clock = f.clock.Add(time.Hour)
	_, err = f.Save(bg, other, "Diary", doc(mention(id, title), para("more"))) // and a version that mentions it
	must(t, err)

	exec := func(q string, args ...any) { t.Helper(); _, err := f.db.Exec(q, args...); must(t, err) }
	exec(`INSERT INTO chunks (note_id, ord, text, hash, embedder, vector) VALUES (?, 0, ?, 'h', 'e', x'00')`, id, title+"\n"+phrase)
	exec(`INSERT INTO task_scans VALUES (?, 'hash')`, id)
	exec(`INSERT INTO tasks (id, note_id, fingerprint, text, source, created_at, updated_at) VALUES ('t1', ?, 'fp', ?, 'suggested', 1, 1)`, id, phrase)
	exec(`INSERT INTO agent_runs (id, started_at, provider, model, locality, prompt) VALUES ('r1', 1, '', '', '', 'what is it?'), ('r2', 1, '', '', '', 'unrelated')`)
	inner, _ := json.Marshal(map[string]string{"text": "Note:\n" + phrase})
	outer, _ := json.Marshal(map[string]string{"result": string(inner)})
	exec(`INSERT INTO agent_events VALUES ('r1', 1, 1, 'tool_result', ?), ('r2', 1, 1, 'final', '{}')`, string(outer))
	exec(`INSERT INTO sync_records (key, vv, mtime, origin, hash, lost, pending) VALUES (?, '{"a":3}', 1, 'a', 'secrethash', 'losthash', ?)`, "note:"+id, phrase)

	// As text, as the version's packed bytes, and as the pictures.
	secrets := [][]byte{[]byte("marzipan"), []byte("obsidian key"), []byte("Quixotic"), []byte("quixot"), packed[:24], []byte("zanzibar"), []byte("mauritius"), []byte("secrethash"), []byte("losthash")}
	if n := len(f.find(secrets...)); n < 5 {
		t.Fatalf("the search finds too little before locking for this to prove anything: %d", n)
	}
	f.lock(id)
	if left := f.find(secrets...); len(left) > 0 {
		t.Fatalf("still readable in: %v", left)
	}

	// Editing it while unlocked leaves nothing either, its new files included.
	_, err = f.Save(bg, id, "Quixotic again", doc(para("the marzipan vault moved")))
	must(t, err)
	up := httptest.NewRequest("POST", "/media?note="+id, strings.NewReader("more zanzibar pixels"))
	up.Header.Set("X-Filename", "new%20pic.png")
	w := httptest.NewRecorder()
	f.Handler(http.NotFoundHandler()).ServeHTTP(w, up)
	if w.Code != 200 {
		t.Fatalf("upload: %d %s", w.Code, w.Body)
	}
	if left := f.find(secrets...); len(left) > 0 {
		t.Fatalf("after an edit, readable in: %v", left)
	}

	if f.count(`SELECT COUNT(*) FROM agent_runs WHERE id = 'r1'`) != 0 || f.count(`SELECT COUNT(*) FROM agent_runs WHERE id = 'r2'`) != 1 {
		t.Fatal("only the run that quoted the note should go from the log")
	}
	if n, _ := f.notes.Get(bg, other); !strings.Contains(n.Body, notes.LockedTitle) || !strings.Contains(n.Body, "more") {
		t.Fatalf("the note mentioning it: %s", n.Body)
	}
	if n := f.count(`SELECT COUNT(*) FROM sync_records WHERE key = ? AND vv = '{"a":3}'`, "note:"+id); n != 1 {
		t.Fatal("sync's edit count for it must survive")
	}
	// The search index still lines up with the notes after being rebuilt.
	if n := f.count(`SELECT COUNT(*) FROM notes_fts JOIN notes n ON n.rowid = notes_fts.rowid WHERE notes_fts MATCH 'diary' AND n.id = ?`, other); n != 1 {
		t.Fatal("search lost another note")
	}
	if f.count(`SELECT scrub FROM vault`) != 0 {
		t.Fatal("the wipe wasn't recorded as finished")
	}
}

func TestLockAndRemoveGiveEverythingBack(t *testing.T) {
	f := newVault(t)
	image, oldImage := bytes.Repeat([]byte("picture "), 300_000), []byte("the old one") // the first spans pieces
	src, oldSrc := f.file(image), f.file(oldImage)
	id := f.note("Trip", doc(para("first draft"), pic(oldSrc)))
	f.clock = f.clock.Add(time.Hour)
	body := doc(para("TODO: call the bank by friday"), pic(src))
	_, err := f.Save(bg, id, "Trip", body)
	must(t, err)
	must(t, f.notes.SetIcon(bg, id, "plane"))
	ts := tasks.NewService(f.db, true)
	must(t, ts.SyncNote(bg, id, "TODO: call the bank by friday"))
	list, _ := ts.List(bg, true)
	if len(list) != 1 {
		t.Fatalf("want one found task, got %+v", list)
	}
	must(t, ts.SetDone(bg, list[0].ID, true))
	_, err = ts.Add(bg, "My own task", nil, id, tasks.SourceManual)
	must(t, err)
	before, _ := f.notes.Get(bg, id)
	versions, _ := f.notes.Versions(bg, id)

	f.lock(id)
	if list, _ := ts.List(bg, true); len(list) != 1 || list[0].Text != "My own task" {
		t.Fatalf("tasks while locked: %+v", list)
	}
	if n, _ := f.notes.Get(bg, id); n.Title != notes.LockedTitle || n.Body != "" || n.Plain != "" || !n.Locked || n.Icon != "plane" {
		t.Fatalf("the rest of the app sees: %+v", n)
	}
	n, err := f.Get(bg, id)
	must(t, err)
	if !n.Open || n.Title != "Trip" || !strings.Contains(n.Body, "call the bank") || strings.Contains(n.Body, "/media/") {
		t.Fatalf("unlocked: %+v", n)
	}
	if code, got := f.get(sealedRef.FindString(n.Body)); code != 200 || !bytes.Equal(got, image) {
		t.Fatalf("the picture: %d, %d bytes", code, len(got))
	}
	if got, _ := f.Versions(bg, id); len(got) != len(versions) || got[0].ID != versions[0].ID || got[0].Chars != versions[0].Chars {
		t.Fatalf("history: %+v, was %+v", got, versions)
	}
	if entries, _ := os.ReadDir(filepath.Join(f.root, "media")); len(entries) != 0 {
		t.Fatalf("%d originals left", len(entries))
	}

	must(t, f.Remove(bg, id))
	after, err := f.notes.Get(bg, id)
	must(t, err)
	if after.UpdatedAt != before.UpdatedAt+1 {
		t.Fatalf("updated_at %d → %d", before.UpdatedAt, after.UpdatedAt)
	}
	after.UpdatedAt = before.UpdatedAt
	if after != before {
		t.Fatalf("was %+v\nnow %+v", before, after)
	}
	ver, err := f.notes.GetVersion(bg, id, versions[0].ID)
	must(t, err)
	if !strings.Contains(ver.Body, oldSrc) {
		t.Fatalf("the old version: %s", ver.Body)
	}
	for s, want := range map[string][]byte{src: image, oldSrc: oldImage} {
		p, _ := f.media.Path(s)
		if got, _ := os.ReadFile(p); !bytes.Equal(got, want) {
			t.Fatalf("%s didn't come back", s)
		}
	}
	list, _ = ts.List(bg, true)
	if i := slices.IndexFunc(list, func(x tasks.Task) bool { return strings.Contains(x.Text, "bank") }); len(list) != 2 || i < 0 || !list[i].Done {
		t.Fatalf("tasks after: %+v", list)
	}
	if f.count(`SELECT (SELECT COUNT(*) FROM locked_notes) + (SELECT COUNT(*) FROM locked_versions) + (SELECT COUNT(*) FROM locked_files)`) != 0 {
		t.Fatal("sealed rows left")
	}
	if entries, _ := os.ReadDir(f.dir); len(entries) != 0 {
		t.Fatalf("%d sealed files left", len(entries))
	}
}

func TestClosedMeansClosed(t *testing.T) {
	f := newVault(t)
	id := f.note("Secret", doc(para("inside"), pic(f.file([]byte("pixels")))))
	f.lock(id)
	n, _ := f.Get(bg, id)
	src := sealedRef.FindString(n.Body)
	copied, err := f.OpenCopy(bg, src)
	must(t, err)
	f.Close()

	if _, err := os.Stat(copied); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the decrypted copy outlived the vault being open")
	}
	if n, err := f.Get(bg, id); err != nil || n.Open || n.Body != "" || n.Title != notes.LockedTitle {
		t.Fatalf("closed, it shows %+v %v", n, err)
	}
	if code, _ := f.get(src); code != 404 {
		t.Fatalf("closed, its picture answers %d", code)
	}
	if list, _ := f.Titles(bg); len(list) != 0 {
		t.Fatalf("titles: %v", list)
	}
	for what, err := range map[string]error{
		"save":     second(f.Save(bg, id, "", "")),
		"versions": second(f.Versions(bg, id)),
		"lock":     second(f.Lock(bg, f.note("Other", doc(para("x"))))),
		"remove":   f.Remove(bg, id),
		"add file": second(f.AddFile(bg, id, "a.png", strings.NewReader("x"))),
	} {
		if !errors.Is(err, ErrClosed) {
			t.Errorf("%s while closed: %v", what, err)
		}
	}
	if err := f.Unlock(bg, "wrong horse"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	must(t, f.Unlock(bg, password))
	if n, _ := f.Get(bg, id); !strings.Contains(n.Body, "inside") {
		t.Fatal("the blank save went through")
	}
}

func second[T any](_ T, err error) error { return err }

func TestClosesByItselfWhenUnused(t *testing.T) {
	f := newVault(t)
	f.CloseAfter(10 * time.Minute)
	f.clock = f.clock.Add(9 * time.Minute)
	f.Touch()
	f.clock = f.clock.Add(9 * time.Minute)
	if !f.isOpen() {
		t.Fatal("closed while in use")
	}
	f.clock = f.clock.Add(2 * time.Minute) // a night asleep looks the same
	f.Touch()                              // too late to keep it open
	if f.isOpen() {
		t.Fatal("still open")
	}
	if _, err := f.vaultKey(); !errors.Is(err, ErrClosed) {
		t.Fatal("the key is still handed out")
	}
}

func TestPasswordAndRecoveryKey(t *testing.T) {
	f := newVault(t)
	id := f.note("Secret", doc(para("inside")))
	f.lock(id)
	reads := func() bool { n, err := f.Get(bg, id); return err == nil && strings.Contains(n.Body, "inside") }

	if _, err := f.Create(bg, "another password"); !errors.Is(err, ErrInUse) {
		t.Fatalf("a new vault over locked notes: %v", err)
	}
	if err := f.ChangePassword(bg, "wrong horse", "new password"); !errors.Is(err, ErrWrongPassword) {
		t.Fatal(err)
	}
	if err := f.ChangePassword(bg, password, "short"); !errors.Is(err, ErrShort) {
		t.Fatal(err)
	}
	must(t, f.ChangePassword(bg, password, "nouveau mot de passe é"))
	f.Close()
	if err := f.Unlock(bg, password); !errors.Is(err, ErrWrongPassword) {
		t.Fatal("the old password still works")
	}
	must(t, f.Unlock(bg, "nouveau mot de passe e\u0301")) // é typed as two characters
	if !reads() {
		t.Fatal("not readable after changing the password")
	}

	f.Close()
	if err := f.Recover(bg, newRecoveryKey(), "from recovery"); !errors.Is(err, ErrWrongRecovery) {
		t.Fatal(err)
	}
	must(t, f.Recover(bg, " "+strings.ToLower(strings.ReplaceAll(f.recovery, "-", " "))+"\n", "from recovery"))
	if !reads() {
		t.Fatal("not readable after recovering")
	}
	fresh, err := f.NewRecoveryKey(bg, "from recovery")
	must(t, err)
	if err := f.Recover(bg, f.recovery, "from recovery"); !errors.Is(err, ErrWrongRecovery) {
		t.Fatal("the old recovery key still works")
	}
	must(t, f.Recover(bg, fresh, "from recovery"))

	// With nothing locked, a forgotten password can be started over.
	must(t, f.Remove(bg, id))
	f.Close()
	_, err = f.Create(bg, "starting over")
	must(t, err)
	must(t, f.Unlock(bg, "starting over"))
}

func TestEditingALockedNoteKeepsHistory(t *testing.T) {
	f := newVault(t)
	id := f.note("Draft", doc(para("one")))
	f.lock(id)
	save := func(text string) {
		t.Helper()
		_, err := f.Save(bg, id, "Draft", doc(para(text)))
		must(t, err)
	}
	save("two")
	save("three") // same stretch of editing
	f.clock = f.clock.Add(notes.VersionGap + time.Second)
	save("four")
	list, err := f.Versions(bg, id)
	must(t, err)
	if len(list) != 2 || !strings.Contains(list[0].Body, "three") || !strings.Contains(list[1].Body, "one") {
		t.Fatalf("%+v", list)
	}
	f.clock = f.clock.Add(time.Second)
	must(t, f.RestoreVersion(bg, id, list[1].ID))
	if n, _ := f.Get(bg, id); !strings.Contains(n.Body, "one") {
		t.Fatal("not restored")
	}
	if list, _ = f.Versions(bg, id); len(list) != 3 || list[0].Reason != notes.ReasonRestore || !strings.Contains(list[0].Body, "four") {
		t.Fatalf("%+v", list)
	}
	for i := range 30 {
		f.clock = f.clock.Add(time.Hour)
		save(fmt.Sprint("edit ", i))
	}
	if n := f.count(`SELECT COUNT(*) FROM locked_versions`); n != notes.MaxVersions {
		t.Fatalf("%d versions kept", n)
	}
}

// Whatever path writes to a locked note, the database itself says no.
func TestDatabaseRefusesPlainText(t *testing.T) {
	f := newVault(t)
	id := f.note("Secret", doc(para("inside")))
	f.lock(id)
	if _, err := f.notes.Save(bg, id, "Secret", doc(para("in the clear"))); !errors.Is(err, notes.ErrLocked) {
		t.Fatalf("save: %v", err)
	}
	if err := f.notes.ApplySyncedContent(bg, notes.SyncedContent{ID: id, Title: "x", Body: doc(para("y")), UpdatedAt: 5}, true); err == nil {
		t.Fatal("sync wrote into it")
	}
	for _, q := range []string{
		`INSERT INTO chunks (note_id, ord, text, hash, embedder, vector) VALUES (?, 0, 'x', 'h', 'e', x'00')`,
		`INSERT INTO note_versions (id, note_id, title, body, chars, reason, created_at) VALUES ('v', ?, 'x', x'00', 1, 'edit', 1)`,
		`INSERT INTO tasks (id, note_id, fingerprint, text, source, created_at, updated_at) VALUES ('t', ?, 'fp', 'x', 'extracted', 1, 1)`,
		`INSERT INTO task_scans VALUES (?, 'h')`,
	} {
		_, err := f.db.Exec(q, id)
		must(t, err)
	}
	if n := f.count(`SELECT (SELECT COUNT(*) FROM chunks) + (SELECT COUNT(*) FROM note_versions) + (SELECT COUNT(*) FROM tasks) + (SELECT COUNT(*) FROM task_scans)`); n != 0 {
		t.Fatalf("%d leftovers stored", n)
	}
	if ids, _ := f.notes.AllIDs(bg); len(ids) != 0 {
		t.Fatal("indexing and export would read it")
	}
}

func TestFilesFollowPastes(t *testing.T) {
	f := newVault(t)
	shared := f.file([]byte("shared pixels"))
	f.note("Plain", doc(pic(shared)))
	id := f.note("Secret", doc(pic(shared)))
	res, err := f.Lock(bg, id)
	must(t, err)
	if res.StillPlain != 1 {
		t.Fatalf("a picture another note shows stays: %+v", res)
	}
	if p, _ := f.media.Path(shared); !exists(p) {
		t.Fatal("the other note lost its picture")
	}
	n, _ := f.Get(bg, id)
	src := sealedRef.FindString(n.Body)

	// Into another locked note: a copy of its own, made once however often it saves.
	second := f.note("Second", doc(para("x")))
	f.lock(second)
	for i := range 3 {
		_, err := f.Save(bg, second, "Second", doc(para(fmt.Sprint(i)), pic(src), pic(shared)))
		must(t, err)
	}
	if n := f.count(`SELECT COUNT(*) FROM locked_files WHERE note_id = ?`, second); n != 2 {
		t.Fatalf("%d copies", n)
	}
	// Into an ordinary one: an ordinary file.
	open := f.note("Open", doc(pic(src)))
	if n, _ := f.notes.Get(bg, open); !strings.Contains(n.Body, shared) {
		t.Fatalf("%s", n.Body)
	}
	must(t, f.Remove(bg, id))
	n, _ = f.Get(bg, second)
	for _, ref := range sealedRef.FindAllString(n.Body, -1) {
		if code, got := f.get(ref); code != 200 || string(got) != "shared pixels" {
			t.Fatalf("the copy: %d %q", code, got)
		}
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestUnusedSealedFilesGo(t *testing.T) {
	f := newVault(t)
	id := f.note("Secret", doc(para("x"), pic(f.file([]byte("kept")))))
	f.lock(id)
	dropped, err := f.AddFile(bg, id, "a.png", strings.NewReader("never saved into the text"))
	must(t, err)
	gone := f.note("Deleted", doc(pic(f.file([]byte("gone")))))
	f.lock(gone)
	must(t, f.notes.Delete(bg, gone))
	must(t, f.notes.DeleteForever(bg, gone))
	f.Close()
	f.clock = f.clock.Add(2 * time.Hour)

	next := f.openAgain(f.db, f.media)
	next.sweep(bg)
	must(t, next.Unlock(bg, password))
	entries, _ := os.ReadDir(f.dir)
	if len(entries) != 1 || strings.Contains(dropped.Src, entries[0].Name()) {
		t.Fatalf("%d files left", len(entries))
	}
	if n, _ := next.Get(bg, id); !strings.Contains(n.Body, entries[0].Name()) {
		t.Fatal("the wrong one stayed")
	}
}

func TestInterruptedWipeIsFinishedAtTheNextStart(t *testing.T) {
	f := newVault(t)
	f.lock(f.note("Secret", doc(para("x"))))
	_, err := f.db.Exec(`UPDATE vault SET scrub = 1`)
	must(t, err)
	f.openAgain(f.db, f.media).finishScrub(bg)
	if f.count(`SELECT scrub FROM vault`) != 0 {
		t.Fatal("not finished")
	}
}

func TestSealedFiles(t *testing.T) {
	key := random(keySize)
	for _, size := range []int{0, 1, pieceSize - 1, pieceSize, pieceSize + 1, 3*pieceSize + 77} {
		plain := random(size)
		path := filepath.Join(t.TempDir(), "f")
		var buf bytes.Buffer
		must(t, sealFile(&buf, bytes.NewReader(plain), key))
		sealed := buf.Bytes()
		read := func(b []byte, key []byte) ([]byte, error) {
			must(t, os.WriteFile(path, b, 0o600))
			s, err := openSealedFile(path, key)
			if err != nil {
				return nil, err
			}
			defer s.Close()
			return io.ReadAll(s)
		}
		if got, err := read(sealed, key); err != nil || !bytes.Equal(got, plain) {
			t.Fatalf("%d bytes: %v", size, err)
		}
		if _, err := read(sealed, random(keySize)); err == nil {
			t.Fatalf("%d bytes: opened with another key", size)
		}
		flipped := bytes.Clone(sealed)
		flipped[len(flipped)/2] ^= 1
		if _, err := read(flipped, key); err == nil {
			t.Fatalf("%d bytes: a changed byte went unnoticed", size)
		}
		for _, cut := range []int{len(sealed) - 1, prefixSize + pieceSize + tagSize, prefixSize, 3} {
			if cut >= len(sealed) {
				continue
			}
			if _, err := read(sealed[:cut], key); err == nil {
				t.Fatalf("%d bytes cut to %d went unnoticed", size, cut)
			}
		}
		if size > 2*pieceSize {
			swapped := bytes.Clone(sealed)
			p := pieceSize + tagSize
			copy(swapped[prefixSize:], sealed[prefixSize+p:prefixSize+2*p])
			copy(swapped[prefixSize+p:], sealed[prefixSize:prefixSize+p])
			if _, err := read(swapped, key); err == nil {
				t.Fatal("swapped pieces went unnoticed")
			}
			must(t, os.WriteFile(path, sealed, 0o600))
			s, err := openSealedFile(path, key)
			must(t, err)
			s.Seek(-100, io.SeekEnd)
			tail, _ := io.ReadAll(s)
			s.Seek(pieceSize-5, io.SeekStart)
			mid := make([]byte, 10)
			io.ReadFull(s, mid)
			s.Close()
			if !bytes.Equal(tail, plain[size-100:]) || !bytes.Equal(mid, plain[pieceSize-5:pieceSize+5]) {
				t.Fatal("reading from the middle is wrong")
			}
		}
	}
}

func TestSealedValuesCantBePassedOff(t *testing.T) {
	f := newVault(t)
	a, b := f.note("A", doc(para("aaa"))), f.note("B", doc(para("bbb")))
	f.lock(a)
	f.lock(b)
	_, err := f.db.Exec(`UPDATE locked_notes SET content = (SELECT content FROM locked_notes WHERE note_id = ?) WHERE note_id = ?`, a, b)
	must(t, err)
	if _, err := f.Get(bg, b); !errors.Is(err, errSealed) {
		t.Fatalf("A's text opened as B's: %v", err)
	}
	_, err = f.db.Exec(`UPDATE locked_notes SET (key, content) = (SELECT key, content FROM locked_notes WHERE note_id = ?) WHERE note_id = ?`, a, b)
	must(t, err)
	if _, err := f.Get(bg, b); !errors.Is(err, errSealed) {
		t.Fatalf("A's key opened as B's: %v", err)
	}
	if n, err := f.Get(bg, a); err != nil || !strings.Contains(n.Body, "aaa") {
		t.Fatal("A itself is fine")
	}
}

func TestRealCostIsWorthIt(t *testing.T) {
	start := time.Now()
	defaultCost.passwordKey(password, random(16))
	if d := time.Since(start); d < 30*time.Millisecond || d > 5*time.Second {
		t.Fatalf("a password check takes %v", d)
	}
}

func TestBackupCarriesLockedNotesEncrypted(t *testing.T) {
	f := newVault(t)
	id := f.note("Secret", doc(para("the marzipan key"), pic(f.file([]byte("zanzibar pixels")))))
	f.lock(id)
	zip := filepath.Join(t.TempDir(), "b.zip")
	must(t, transfer.Backup(bg, f.db, f.root, zip))

	other := &fixture{t: t, root: t.TempDir(), clock: time.Now()}
	_, err := transfer.StageRestore(zip, other.root)
	must(t, err)
	if left := other.find([]byte("marzipan"), []byte("zanzibar")); len(left) > 0 {
		t.Fatalf("readable in the backup's %v", left)
	}
	dbPath := filepath.Join(other.root, "thynote.db")
	_, err = transfer.ApplyPendingRestore(dbPath)
	must(t, err)
	db, err := store.Open(dbPath)
	must(t, err)
	defer db.Close()
	ms, err := media.New(filepath.Join(other.root, "media"))
	must(t, err)
	other.Vault = other.openAgain(db, ms)
	must(t, other.Unlock(bg, password))
	n, err := other.Get(bg, id)
	must(t, err)
	if code, got := other.get(sealedRef.FindString(n.Body)); n.Title != "Secret" || code != 200 || string(got) != "zanzibar pixels" {
		t.Fatalf("restored: %+v %d %q", n, code, got)
	}
}
