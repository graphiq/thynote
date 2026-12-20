package syncer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"thynote/internal/media"
	"thynote/internal/notes"
	"thynote/internal/schedule"
	"thynote/internal/secrets"
	dbstore "thynote/internal/store"
	"thynote/internal/tasks"
)

var bg = context.Background()

// computer is one of the user's machines: a full database of its own.
type computer struct {
	t      *testing.T
	dbPath string
	st     *store
	notes  *notes.Service
	tasks  *tasks.Service
	blocks *schedule.Service
	media  *media.Store
}

func newComputer(t *testing.T) *computer {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "thynote.db")
	db, err := dbstore.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, err := media.New(filepath.Join(dir, "media"))
	if err != nil {
		t.Fatal(err)
	}
	ns := notes.NewService(db)
	st, err := newStore(bg, db, ns, ms)
	if err != nil {
		t.Fatal(err)
	}
	c := &computer{t: t, dbPath: dbPath, st: st, notes: ns, tasks: tasks.NewService(db, true), blocks: schedule.NewService(db), media: ms}
	return c
}

// meet is one conversation between two computers.
func meet(t *testing.T, a, b *computer) {
	t.Helper()
	x, y := net.Pipe()
	defer x.Close()
	defer y.Close()
	errs := make(chan error, 1)
	go func() {
		_, err := exchange(bg, y, b.st, false)
		errs <- err
		b.derive()
	}()
	if _, err := exchange(bg, x, a.st, true); err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if err := <-errs; err != nil {
		t.Fatalf("exchange (answering): %v", err)
	}
	a.derive()
}

// derive does what the app does for notes that arrived: work out their tasks.
func (c *computer) derive() {
	ids := c.st.changedNotes
	c.st.changedNotes = nil
	for _, id := range ids {
		if _, plain, err := c.notes.Plain(bg, id); err == nil {
			c.tasks.SyncNote(bg, id, plain)
		}
	}
}

// settle lets computers talk until nothing changes, and fails if they don't.
func settle(t *testing.T, cs ...*computer) {
	t.Helper()
	for round := 0; round < 12; round++ {
		for i := range cs {
			for j := i + 1; j < len(cs); j++ {
				meet(t, cs[i], cs[j])
			}
		}
		same := true
		first := cs[0].state()
		for _, c := range cs[1:] {
			same = same && c.state() == first
		}
		if same {
			before := cs[0].digest()
			meet(t, cs[0], cs[len(cs)-1])
			if cs[0].digest() == before {
				return
			}
		}
	}
	for _, c := range cs {
		t.Log(c.state())
	}
	t.Fatal("the computers never agreed")
}

func (c *computer) digest() string {
	c.st.scan(bg)
	recs, err := c.st.records(bg)
	if err != nil {
		c.t.Fatal(err)
	}
	return digest(recs)
}

// state is everything the user can see, in a comparable form.
func (c *computer) state() string {
	var lines []string
	metas, err := c.st.allMeta(bg)
	if err != nil {
		c.t.Fatal(err)
	}
	for _, m := range metas {
		b, err := c.st.payload(bg, kindNote+m.ID)
		if err != nil {
			c.t.Fatal(err)
		}
		var n notes.SyncedContent
		json.Unmarshal(b, &n)
		lines = append(lines, fmt.Sprintf("note %s %q %q folder=%q icon=%q trashed=%v", m.ID, n.Title, n.Body, m.Folder, m.Icon, m.DeletedAt != nil))
	}
	folders, _ := c.st.allFolders(bg)
	for _, f := range folders {
		lines = append(lines, "folder "+f.Name+" "+f.Color)
	}
	whole, _, _ := c.st.allTasks(bg, map[string]*Record{})
	for _, t := range whole {
		lines = append(lines, fmt.Sprintf("task %s %q done=%v %s", taskKey(t), t.Text, t.Done, t.Source))
	}
	bs, _ := c.st.allBlocks(bg)
	for _, b := range bs {
		lines = append(lines, fmt.Sprintf("block %s %q", b.ID, b.Title))
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

func doc(text string) string {
	return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + text + `"}]}]}`
}

func TestEverythingReachesTheOtherComputer(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	n, _ := a.notes.CreateFromText(bg, "Lecture 4", "heaps", "School/Data Structures")
	a.notes.SetIcon(bg, n.ID, "books")
	a.tasks.Add(bg, "Call the bank", nil, "", tasks.SourceManual)
	a.blocks.Put(bg, schedule.Block{Title: "Physics", Weekday: 2, StartMin: 600, EndMin: 660})
	m, _ := b.notes.CreateFromText(bg, "Groceries", "eggs", "")
	settle(t, a, b)

	got, err := b.notes.Get(bg, n.ID)
	if err != nil || got.Title != "Lecture 4" || got.Folder != "School/Data Structures" || got.Icon != "books" {
		t.Fatalf("on the second computer: %+v %v", got, err)
	}
	if _, err := a.notes.Get(bg, m.ID); err != nil {
		t.Fatal("the second computer's note didn't reach the first")
	}
	if list, _ := b.tasks.List(bg, true); len(list) != 1 || list[0].Text != "Call the bank" {
		t.Fatalf("tasks: %+v", list)
	}
	if list, _ := b.blocks.List(bg); len(list) != 1 || list[0].Title != "Physics" {
		t.Fatalf("schedule: %+v", list)
	}
	// Searchable on arrival: the derived text was built here.
	if _, plain, _ := b.notes.Plain(bg, n.ID); !strings.Contains(plain, "heaps") {
		t.Fatalf("plain text: %q", plain)
	}
}

func TestEditsDeletesAndRestoresFollow(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	n, _ := a.notes.CreateFromText(bg, "Plan", "first", "")
	settle(t, a, b)

	a.notes.Save(bg, n.ID, "Plan", doc("second"))
	settle(t, a, b)
	if got, _ := b.notes.Get(bg, n.ID); !strings.Contains(got.Body, "second") {
		t.Fatalf("edit: %s", got.Body)
	}
	b.notes.Delete(bg, n.ID)
	settle(t, a, b)
	if _, err := a.notes.Get(bg, n.ID); err == nil {
		t.Fatal("trashing didn't follow")
	}
	a.notes.Restore(bg, n.ID)
	settle(t, a, b)
	if _, err := b.notes.Get(bg, n.ID); err != nil {
		t.Fatal("restoring didn't follow")
	}
	b.notes.Delete(bg, n.ID)
	b.notes.DeleteForever(bg, n.ID)
	settle(t, a, b)
	if trash, _ := a.notes.Trash(bg, 10); len(trash) != 0 {
		t.Fatalf("deleted for good, still here: %+v", trash)
	}
}

// Both computers edited offline: one edit wins everywhere, and the other is
// in that note's history on the computer it was written on.
func TestConflictKeepsTheLosingEdit(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	n, _ := a.notes.CreateFromText(bg, "Essay", "start", "")
	settle(t, a, b)

	a.notes.Save(bg, n.ID, "Essay", doc("edited on the laptop"))
	time.Sleep(5 * time.Millisecond)
	b.notes.Save(bg, n.ID, "Essay", doc("edited on the desktop"))
	settle(t, a, b)

	for _, c := range []*computer{a, b} {
		if got, _ := c.notes.Get(bg, n.ID); !strings.Contains(got.Body, "desktop") {
			t.Fatalf("the later edit should win: %s", got.Body)
		}
	}
	versions, _ := a.notes.Versions(bg, n.ID)
	i := slices.IndexFunc(versions, func(v notes.Version) bool { return v.Reason == notes.ReasonConflict })
	if i < 0 {
		t.Fatalf("no conflict version: %+v", versions)
	}
	v, _ := a.notes.GetVersion(bg, n.ID, versions[i].ID)
	if !strings.Contains(v.Body, "laptop") {
		t.Fatalf("the losing edit is gone: %s", v.Body)
	}
}

func TestMoveOnOneAndEditOnTheOtherBothSurvive(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	n, _ := a.notes.CreateFromText(bg, "Trip", "pack", "")
	settle(t, a, b)
	a.notes.Move(bg, n.ID, "Personal")
	b.notes.Save(bg, n.ID, "Trip", doc("pack the jacket"))
	settle(t, a, b)
	got, _ := a.notes.Get(bg, n.ID)
	if got.Folder != "Personal" || !strings.Contains(got.Body, "jacket") {
		t.Fatalf("%+v", got)
	}
}

// A note edited on one computer while trashed on the other keeps the edit.
func TestEditWhileTrashedElsewhereIsKept(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	n, _ := a.notes.CreateFromText(bg, "Draft", "one", "")
	settle(t, a, b)
	a.notes.Delete(bg, n.ID)
	b.notes.Save(bg, n.ID, "Draft", doc("two"))
	settle(t, a, b)
	trash, _ := a.notes.Trash(bg, 10)
	if len(trash) != 1 {
		t.Fatalf("trash: %+v", trash)
	}
	if !strings.Contains(a.state(), "two") {
		t.Fatal("the edit was lost")
	}
}

func TestDeletedFolderStaysDeleted(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	n, _ := a.notes.CreateFromText(bg, "Old", "x", "Archive/2019")
	settle(t, a, b)
	if err := a.notes.DeleteFolder(bg, "Archive"); err != nil {
		t.Fatal(err)
	}
	settle(t, a, b)
	settle(t, a, b)
	if strings.Contains(b.state(), "folder Archive") {
		t.Fatalf("the folder came back:\n%s", b.state())
	}
	if got, err := b.notes.Get(bg, n.ID); err != nil || got.Folder == "Archive/2019" {
		t.Fatalf("the note: %+v %v", got, err)
	}
}

// A task found in a note's text is worked out on each computer, but ticking
// it off is the user's and syncs.
func TestTickingAFoundTaskFollows(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	n, _ := a.notes.CreateFromText(bg, "Week", "Remember to email the landlord", "")
	a.tasks.SyncNote(bg, n.ID, "Remember to email the landlord")
	settle(t, a, b)
	listA, _ := a.tasks.List(bg, true)
	if len(listA) != 1 {
		t.Fatalf("tasks: %+v", listA)
	}
	a.tasks.SetDone(bg, listA[0].ID, true)
	settle(t, a, b)
	settle(t, a, b)
	listB, _ := b.tasks.List(bg, true)
	if len(listB) != 1 || !listB[0].Done {
		t.Fatalf("on the second computer: %+v", listB)
	}
}

func TestImagesTravelWithNotes(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	data := bytes.Repeat([]byte("picture"), 400000) // bigger than one transfer chunk
	saved, _ := a.media.Save("map.png", bytes.NewReader(data))
	n, _ := a.notes.Create(bg, "", "")
	a.notes.Save(bg, n.ID, "Map", `{"type":"doc","content":[{"type":"media","attrs":{"src":"`+saved.Src+`","name":"map.png"}}]}`)
	settle(t, a, b)
	p, ok := b.media.Path(saved.Src)
	if !ok {
		t.Fatal("no path")
	}
	got, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("the file didn't arrive intact: %v", err)
	}
}

// With nothing new, computers don't keep rewriting each other's records.
func TestQuietWhenNothingChanged(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	a.notes.CreateFromText(bg, "One", "x", "School")
	a.tasks.Add(bg, "Task", nil, "", tasks.SourceManual)
	settle(t, a, b)
	before := a.digest() + b.digest()
	for range 4 {
		meet(t, a, b)
	}
	if a.digest()+b.digest() != before {
		t.Fatal("records changed with no edits")
	}
}

// A database restored from a backup goes back in time; its next edits must
// not be mistaken for ones the other computer has already seen.
func TestRestoredComputerDoesNotReuseItsCounter(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	n, _ := a.notes.CreateFromText(bg, "Note", "v1", "")
	settle(t, a, b)
	raw, _ := a.st.db.QueryContext(bg, `SELECT 1`)
	raw.Close()
	snapshot := map[string]Record{}
	recs, _ := a.st.records(bg)
	for k, r := range recs {
		snapshot[k] = *r
	}
	a.notes.Save(bg, n.ID, "Note", doc("v2"))
	settle(t, a, b)

	// Back in time, as a restore would do.
	for _, r := range snapshot {
		putRecord(bg, a.st.db, r)
	}
	a.notes.ApplySyncedContent(bg, notes.SyncedContent{ID: n.ID, Title: "Note", Body: doc("v1"), UpdatedAt: 1}, false)
	a.st.freshReplica(bg)
	a.notes.Save(bg, n.ID, "Note", doc("v3 after restore"))
	settle(t, a, b)
	if got, _ := b.notes.Get(bg, n.ID); !strings.Contains(got.Body, "v3") {
		t.Fatalf("the edit after a restore was ignored: %s", got.Body)
	}
}

// Random edits on three computers, meeting in random pairs, always end up
// the same on all three.
func TestRandomEditsAlwaysConverge(t *testing.T) {
	for seed := int64(1); seed <= 12; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			r := rand.New(rand.NewSource(seed))
			cs := []*computer{newComputer(t), newComputer(t), newComputer(t)}
			var ids []string
			folders := []string{"", "School", "School/Math", "Personal", "Work/Q3"}
			for step := 0; step < 90; step++ {
				c := cs[r.Intn(len(cs))]
				pick := func() string {
					if len(ids) == 0 {
						return ""
					}
					return ids[r.Intn(len(ids))]
				}
				switch r.Intn(10) {
				case 0, 1:
					if n, err := c.notes.CreateFromText(bg, fmt.Sprintf("Note %d", step), "text", folders[r.Intn(len(folders))]); err == nil {
						ids = append(ids, n.ID)
					}
				case 2, 3, 4:
					c.notes.Save(bg, pick(), "Edited", doc(fmt.Sprintf("edit %d", step)))
				case 5:
					c.notes.Move(bg, pick(), folders[r.Intn(len(folders))])
				case 6:
					c.notes.Delete(bg, pick())
				case 7:
					c.notes.Restore(bg, pick())
				case 8:
					c.tasks.Add(bg, fmt.Sprintf("Task %d", step), nil, "", tasks.SourceManual)
				case 9:
					if r.Intn(3) == 0 {
						c.notes.DeleteFolder(bg, folders[1+r.Intn(len(folders)-1)])
					} else {
						c.notes.DeleteForever(bg, pick())
					}
				}
				if r.Intn(5) == 0 {
					i := r.Intn(len(cs))
					meet(t, cs[i], cs[(i+1+r.Intn(len(cs)-1))%len(cs)])
				}
			}
			settle(t, cs...)
		})
	}
}

// ---------- USB drive ----------

func paired(t *testing.T, cs ...*computer) []driveKeys {
	t.Helper()
	ids := make([]*Identity, len(cs))
	for i, c := range cs {
		id, err := createIdentity(secrets.Memory{}, c.dbPath)
		if err != nil {
			t.Fatal(err)
		}
		ids[i], c.st.self = id, id.ID
	}
	out := make([]driveKeys, len(cs))
	for i := range cs {
		out[i].me = ids[i]
		for j := range cs {
			if j != i {
				out[i].peers = append(out[i].peers, ids[j].peerData())
			}
		}
	}
	return out
}

func TestUSBDriveCarriesEverything(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	k := paired(t, a, b)
	drive := t.TempDir()
	data := bytes.Repeat([]byte("photo"), 500000)
	saved, _ := a.media.Save("trip.jpg", bytes.NewReader(data))
	n, _ := a.notes.Create(bg, "School", "")
	a.notes.Save(bg, n.ID, "Secret title", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"private words"}]},{"type":"media","attrs":{"src":"`+saved.Src+`","name":"trip.jpg"}}]}`)
	m, _ := b.notes.CreateFromText(bg, "From the desktop", "hello", "")

	// The drive goes laptop → desktop → laptop.
	for _, step := range []struct {
		c *computer
		k driveKeys
	}{{a, k[0]}, {b, k[1]}, {a, k[0]}} {
		if _, err := syncDrive(bg, drive, step.c.st, step.k); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := b.notes.Get(bg, n.ID); err != nil || got.Folder != "School" {
		t.Fatalf("on the desktop: %+v %v", got, err)
	}
	if _, err := a.notes.Get(bg, m.ID); err != nil {
		t.Fatal("the desktop's note didn't come back")
	}
	p, _ := b.media.Path(saved.Src)
	if got, err := os.ReadFile(p); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("the photo: %v", err)
	}

	// Nothing readable is left on the drive.
	filepath.Walk(drive, func(path string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return err
		}
		raw, _ := os.ReadFile(path)
		for _, secret := range []string{"Secret title", "private words", "trip.jpg", "photophoto", "School"} {
			if bytes.Contains(raw, []byte(secret)) {
				t.Errorf("%s contains %q", filepath.Base(path), secret)
			}
		}
		return nil
	})
}

func TestChangedBundleIsRefused(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	k := paired(t, a, b)
	drive := t.TempDir()
	a.notes.CreateFromText(bg, "Note", "text", "")
	if _, err := syncDrive(bg, drive, a.st, k[0]); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(drive, driveDir, "devices", k[0].me.ID+".bundle")
	good, _ := os.ReadFile(path)

	flipped := slices.Clone(good)
	flipped[len(flipped)/2] ^= 1
	os.WriteFile(path, flipped, 0o644)
	if _, _, err := readBundle(path, k[1]); err == nil {
		t.Fatal("a changed file was accepted")
	}
	os.WriteFile(path, good[:len(good)-200], 0o644)
	if _, _, err := readBundle(path, k[1]); err == nil {
		t.Fatal("a file cut short was accepted")
	}
	os.WriteFile(path, good, 0o644)
	if _, _, err := readBundle(path, k[1]); err != nil {
		t.Fatalf("the intact file: %v", err)
	}
}

// A computer that was removed can't read what's written after that.
func TestRemovedComputerCannotReadTheDrive(t *testing.T) {
	a, b, c := newComputer(t), newComputer(t), newComputer(t)
	k := paired(t, a, b, c)
	k[0].peers = slices.DeleteFunc(k[0].peers, func(p peerData) bool { return p.ID == k[2].me.ID })
	drive := t.TempDir()
	a.notes.CreateFromText(bg, "After the removal", "secret", "")
	if _, err := syncDrive(bg, drive, a.st, k[0]); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(drive, driveDir, "devices", k[0].me.ID+".bundle")
	if _, _, err := readBundle(path, k[1]); err != nil {
		t.Fatalf("the computer still trusted: %v", err)
	}
	if _, _, err := readBundle(path, k[2]); err == nil {
		t.Fatal("the removed computer read the file")
	}
}

func TestSealedStreamsNoticeTampering(t *testing.T) {
	key, _ := randomKey()
	for _, size := range []int{0, 10, chunkSize, chunkSize + 1, 3 * chunkSize} {
		plain := bytes.Repeat([]byte{7}, size)
		var ct bytes.Buffer
		if err := seal(&ct, bytes.NewReader(plain), key); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := open(&out, bytes.NewReader(ct.Bytes()), key); err != nil || !bytes.Equal(out.Bytes(), plain) {
			t.Fatalf("size %d: %v", size, err)
		}
		if err := open(&bytes.Buffer{}, bytes.NewReader(ct.Bytes()[:ct.Len()-1]), key); err == nil {
			t.Fatalf("size %d: cut short, accepted", size)
		}
		if size > chunkSize { // dropping the last whole chunk must be noticed too
			first := 16 + 4 + chunkSize + 16
			if err := open(&bytes.Buffer{}, bytes.NewReader(ct.Bytes()[:first]), key); err == nil {
				t.Fatalf("size %d: last chunk dropped, accepted", size)
			}
		}
	}
}

// ---------- whole engines, over real encrypted connections ----------

type running struct {
	*computer
	e *Engine
}

func startEngine(t *testing.T) running {
	t.Helper()
	c := newComputer(t)
	e, err := New(bg, Config{
		DB: c.st.db, Notes: c.notes, Media: c.media, Secrets: secrets.Memory{}, DBPath: c.dbPath,
		ListenAddr: "127.0.0.1:0", NoDiscovery: true, Tick: 50 * time.Millisecond,
		OnApplied: func(ids []string, _, _ bool) {
			for _, id := range ids {
				if _, plain, err := c.notes.Plain(bg, id); err == nil {
					c.tasks.SyncNote(bg, id, plain)
				}
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Start(bg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Stop)
	return running{c, e}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

func TestPairThenSyncOverTheNetwork(t *testing.T) {
	a, b := startEngine(t), startEngine(t)
	n, _ := a.notes.CreateFromText(bg, "Written before pairing", "hello", "")

	info, err := a.e.StartPairing()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.e.Join(bg, "AAAAA-AAAAA", info.Addresses[0]); err == nil {
		t.Fatal("a wrong code paired")
	}
	if len(a.e.Status(bg).Peers) != 0 || len(b.e.Status(bg).Peers) != 0 {
		t.Fatal("a wrong code left something behind")
	}
	name, err := b.e.Join(bg, strings.ToLower(info.Code), info.Addresses[0])
	if err != nil || name == "" {
		t.Fatalf("join: %q %v", name, err)
	}
	eventually(t, "the first computer's note to arrive", func() bool {
		_, err := b.notes.Get(bg, n.ID)
		return err == nil
	})

	// Edits keep flowing both ways by themselves.
	m, _ := b.notes.CreateFromText(bg, "Written after pairing", "back", "")
	b.e.Kick()
	eventually(t, "the second computer's note to arrive", func() bool {
		_, err := a.notes.Get(bg, m.ID)
		return err == nil
	})

	// Removed: it stops receiving.
	peers := a.e.Status(bg).Peers
	if len(peers) != 1 {
		t.Fatalf("peers: %+v", peers)
	}
	if err := a.e.RemovePeer(bg, peers[0].ID); err != nil {
		t.Fatal(err)
	}
	secret, _ := a.notes.CreateFromText(bg, "After removing it", "private", "")
	a.e.Kick()
	b.e.Kick()
	time.Sleep(700 * time.Millisecond)
	if _, err := b.notes.Get(bg, secret.ID); err == nil {
		t.Fatal("a removed computer still received notes")
	}
}

func TestPairingCodeStopsAfterTooManyWrongTries(t *testing.T) {
	a, b := startEngine(t), startEngine(t)
	info, err := a.e.StartPairing()
	if err != nil {
		t.Fatal(err)
	}
	for range pairAttempts {
		b.e.Join(bg, "ZZZZZ-ZZZZZ", info.Addresses[0])
	}
	eventually(t, "the code to be withdrawn", func() bool { return a.e.Status(bg).Pairing == nil })
	if _, err := b.e.Join(bg, info.Code, info.Addresses[0]); err == nil {
		t.Fatal("the right code still worked after too many wrong ones")
	}
}

// Announcements name nobody, yet a paired computer recognises its partner.
func TestAnnouncementsOnlyMeanSomethingToPartners(t *testing.T) {
	a, b, stranger := startEngine(t), startEngine(t), startEngine(t)
	info, err := a.e.StartPairing()
	if err != nil {
		t.Fatal(err)
	}
	b.e.StartPairing()
	b.e.CancelPairing()
	host := a.e.makeBeacon()
	if !host.Pairing {
		t.Fatal("a computer showing a code should say so")
	}
	b.e.heard(host, net.IPv4(127, 0, 0, 1))
	if len(b.e.hosts) != 1 {
		t.Fatalf("hosts: %v", b.e.hosts)
	}
	if _, err := b.e.Join(bg, info.Code, info.Addresses[0]); err != nil {
		t.Fatal(err)
	}
	stranger.e.StartPairing()
	stranger.e.CancelPairing()
	eventually(t, "the pairing to finish", func() bool { return len(a.e.Status(bg).Peers) == 1 })

	said := a.e.makeBeacon()
	raw, _ := json.Marshal(said)
	if strings.Contains(string(raw), a.e.id.ID) || strings.Contains(string(raw), a.e.id.Name) {
		t.Fatalf("the announcement gives the computer away: %s", raw)
	}
	stranger.e.heard(said, net.IPv4(127, 0, 0, 1))
	if len(stranger.e.heardAt) != 0 {
		t.Fatal("a stranger recognised the computer")
	}
	b.e.heard(said, net.IPv4(127, 0, 0, 1))
	if len(b.e.heardAt) != 1 {
		t.Fatal("its partner didn't recognise it")
	}
}

func TestProbeFindsWhatIsListening(t *testing.T) {
	lis, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer lis.Close()
	port := lis.Addr().(*net.TCPAddr).Port
	found := probe(bg, []string{"127.0.0.1", "127.0.0.2"}, port)
	if !slices.Contains(found, net.JoinHostPort("127.0.0.1", fmt.Sprint(port))) {
		t.Fatalf("found: %v", found)
	}
	for _, h := range nearbyHosts(false) {
		if !net.ParseIP(h).IsPrivate() {
			t.Fatalf("would look at a public address: %s", h)
		}
	}
}

func TestStrangerCannotConnect(t *testing.T) {
	a, stranger := startEngine(t), startEngine(t)
	if _, err := a.e.StartPairing(); err != nil {
		t.Fatal(err)
	}
	a.e.CancelPairing()
	a.notes.CreateFromText(bg, "Private", "x", "")
	if _, err := stranger.e.StartPairing(); err != nil {
		t.Fatal(err)
	}
	// The stranger knows the address and pretends to be paired.
	addr := a.e.lis.Addr().String()
	err := stranger.e.syncPeer(peerRow{peerData: a.e.id.peerData()}, addr)
	if err == nil {
		t.Fatal("a computer that was never paired got through")
	}
	if strings.Contains(stranger.state(), "Private") {
		t.Fatal("a stranger received a note")
	}
}

// lockNow does to the tables what internal/vault does when a note is locked.
func (c *computer) lockNow(id string) {
	c.t.Helper()
	for _, q := range []string{
		`INSERT INTO locked_notes (note_id, key, content, locked_at) VALUES (?, x'00', x'00', 1)`,
		`UPDATE notes SET title = '', body = '', plain = '' WHERE id = ?`,
		`UPDATE sync_records SET hash = '', lost = '', seen = 0, pending = NULL WHERE key = 'note:' || ?`,
	} {
		if _, err := c.st.db.Exec(q, id); err != nil {
			c.t.Fatal(err)
		}
	}
}

func (c *computer) text(id string) string {
	_, plain, _ := c.notes.Plain(bg, id)
	return plain
}

// Locking empties a note's row. No other computer may take that for an edit
// or a deletion, and nothing that arrives may undo it.
func TestLockedNotesStayOutOfSync(t *testing.T) {
	a, b, third := newComputer(t), newComputer(t), newComputer(t)
	n, _ := a.notes.CreateFromText(bg, "Ledger", "numbers", "Money")
	a.tasks.AddSuggested(bg, n.ID, "Check the numbers", "", "numbers")
	settle(t, a, b)

	a.lockNow(n.ID)
	meets := func() {
		for range 3 {
			meet(t, a, b)
			meet(t, third, a)
		}
	}
	meets()
	if got := b.text(n.ID); got != "numbers" {
		t.Fatalf("the other computer now has %q", got)
	}
	if list, _ := third.notes.Recent(bg, 10); len(list) != 0 {
		t.Fatalf("a new computer got %+v", list)
	}

	// Edited, then deleted for good over there: still here, still locked.
	b.notes.Save(bg, n.ID, "Ledger", doc("changed there"))
	meets()
	b.notes.Delete(bg, n.ID)
	meets()
	b.notes.DeleteForever(bg, n.ID)
	meets()
	if got, err := a.notes.Get(bg, n.ID); err != nil || !got.Locked || got.Body != "" {
		t.Fatalf("the locked note: %+v %v", got, err)
	}
	// Everything else still travels.
	m, _ := a.notes.CreateFromText(bg, "Other", "hello", "")
	meets()
	if b.text(m.ID) != "hello" || third.text(m.ID) != "hello" {
		t.Fatal("other notes stopped syncing")
	}
}

func TestUnlockedNotesSyncAgain(t *testing.T) {
	a, b := newComputer(t), newComputer(t)
	n, _ := a.notes.CreateFromText(bg, "Ledger", "numbers", "")
	settle(t, a, b)
	a.lockNow(n.ID)
	meet(t, a, b)
	// As internal/vault does when the lock is removed.
	for _, q := range []string{
		`DELETE FROM locked_notes WHERE note_id = ?`,
		`UPDATE notes SET title = 'Ledger', body = '` + doc("new numbers") + `', plain = 'new numbers', updated_at = updated_at + 1 WHERE id = ?`,
	} {
		if _, err := a.st.db.Exec(q, n.ID); err != nil {
			t.Fatal(err)
		}
	}
	settle(t, a, b)
	if a.text(n.ID) != "new numbers" || b.text(n.ID) != "new numbers" {
		t.Fatalf("%q / %q", a.text(n.ID), b.text(n.ID))
	}
}

// Locked between reading the notes and recording what changed.
func TestLockingDuringAScanDeletesNothing(t *testing.T) {
	a := newComputer(t)
	n, _ := a.notes.CreateFromText(bg, "Ledger", "numbers", "")
	a.st.scan(bg)
	a.lockNow(n.ID)
	a.st.scan(bg)
	recs, _ := a.st.records(bg)
	if r := recs[kindNote+n.ID]; r == nil || r.Deleted {
		t.Fatalf("recorded as deleted: %+v", r)
	}
	// Deleting it for good is meant, and is passed on.
	a.notes.Delete(bg, n.ID)
	a.notes.DeleteForever(bg, n.ID)
	a.st.scan(bg)
	recs, _ = a.st.records(bg)
	if r := recs[kindNote+n.ID]; r == nil || !r.Deleted {
		t.Fatalf("a real deletion isn't: %+v", r)
	}
}
