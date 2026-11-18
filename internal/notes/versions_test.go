package notes

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"thynote/internal/store"
)

func para(text string) string {
	return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + text + `"}]}]}`
}

func versionsService(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	clock := time.Date(2026, 11, 18, 9, 0, 0, 0, time.Local)
	s := NewService(db)
	s.now = func() time.Time { return clock }
	return s, &clock
}

// Autosaves while typing keep one version per stretch of editing, not one
// per save; after a pause, the next edit keeps the state before it.
func TestVersionsFollowStretchesOfEditing(t *testing.T) {
	s, clock := versionsService(t)
	ctx := context.Background()
	n, _ := s.Create(ctx, "", "")
	s.Save(ctx, n.ID, "Lecture", para("first draft")) // empty before: nothing to keep
	for i, text := range []string{"first draft, more", "first draft, more, and more"} {
		*clock = clock.Add(time.Duration(i+1) * time.Second)
		s.Save(ctx, n.ID, "Lecture", para(text))
	}
	v, _ := s.Versions(ctx, n.ID)
	if len(v) != 1 || v[0].Reason != ReasonEdit {
		t.Fatalf("one stretch of typing: %+v", v)
	}
	got, _ := s.GetVersion(ctx, n.ID, v[0].ID)
	if !strings.Contains(got.Body, `"first draft"`) {
		t.Fatalf("kept the wrong state: %s", got.Body)
	}

	// Within the gap: no new version. After it: one more.
	*clock = clock.Add(5 * time.Minute)
	s.Save(ctx, n.ID, "Lecture", para("tweak"))
	*clock = clock.Add(VersionGap)
	s.Save(ctx, n.ID, "Lecture", para("rewritten after lunch"))
	if v, _ := s.Versions(ctx, n.ID); len(v) != 2 {
		t.Fatalf("after a pause: %d versions", len(v))
	}

	// An unchanged save keeps nothing.
	*clock = clock.Add(2 * VersionGap)
	s.Save(ctx, n.ID, "Lecture", para("rewritten after lunch"))
	if v, _ := s.Versions(ctx, n.ID); len(v) != 2 {
		t.Fatalf("an unchanged save kept a version")
	}
}

// The assistant's edits are always versioned first; several edits in one
// request keep one version.
func TestAssistantEditsAreVersioned(t *testing.T) {
	s, clock := versionsService(t)
	ctx := context.Background()
	n, _ := s.CreateFromText(ctx, "Trip", "pack the charger", "")
	s.Save(ctx, n.ID, "Trip", para("pack the charger and the jacket")) // first edit: a version
	*clock = clock.Add(time.Second)
	ai := ByAssistant(ctx)
	s.Save(ai, n.ID, "Trip", para("- charger\n- jacket"))
	*clock = clock.Add(time.Second)
	s.Save(ai, n.ID, "Trip", para("- charger\n- jacket\n- passport"))
	v, _ := s.Versions(ctx, n.ID)
	if len(v) != 2 || v[0].Reason != ReasonAssistant {
		t.Fatalf("versions: %+v", v)
	}
}

// Restoring keeps the current state first, so a restore can be undone.
func TestRestoreVersion(t *testing.T) {
	s, clock := versionsService(t)
	ctx := context.Background()
	n, _ := s.CreateFromText(ctx, "Essay", "original intro", "")
	*clock = clock.Add(time.Second)
	s.Save(ByAssistant(ctx), n.ID, "Essay", para("assistant rewrite"))
	v, _ := s.Versions(ctx, n.ID)
	*clock = clock.Add(time.Second)
	if err := s.RestoreVersion(ctx, n.ID, v[0].ID); err != nil {
		t.Fatal(err)
	}
	cur, _ := s.Get(ctx, n.ID)
	if !strings.Contains(cur.Plain, "original intro") {
		t.Fatalf("not restored: %q", cur.Plain)
	}
	v, _ = s.Versions(ctx, n.ID)
	if len(v) != 2 || v[0].Reason != ReasonRestore {
		t.Fatalf("restore didn't keep the state before it: %+v", v)
	}
	back, _ := s.GetVersion(ctx, n.ID, v[0].ID)
	if !strings.Contains(back.Body, "assistant rewrite") {
		t.Fatalf("the kept state is wrong: %s", back.Body)
	}
}

// At most MaxVersions per note; the oldest go first. Versions go with the
// note when it's deleted for good, and the media sweep sees their files.
func TestVersionsAreCappedAndFollowTheNote(t *testing.T) {
	s, clock := versionsService(t)
	ctx := context.Background()
	n, _ := s.CreateFromText(ctx, "Log", "v0", "")
	for i := 1; i <= MaxVersions+5; i++ {
		*clock = clock.Add(VersionGap + time.Second)
		body := para("v" + string(rune('a'+i%26)) + strings.Repeat("x", i))
		if i == MaxVersions { // recent enough to survive the cap
			body = `{"type":"doc","content":[{"type":"media","attrs":{"name":"map.png","src":"/media/abc.png"}}]}`
		}
		s.Save(ctx, n.ID, "Log", body)
	}
	if v, _ := s.Versions(ctx, n.ID); len(v) != MaxVersions {
		t.Fatalf("%d versions kept, want %d", len(v), MaxVersions)
	}
	var media bool
	s.EachBody(ctx, func(body string) { media = media || strings.Contains(body, "/media/abc.png") })
	if !media {
		t.Fatal("the media sweep can't see a file a kept version shows")
	}
	s.Delete(ctx, n.ID)
	s.DeleteForever(ctx, n.ID)
	if v, _ := s.Versions(ctx, n.ID); len(v) != 0 {
		t.Fatalf("versions outlived their note: %d", len(v))
	}
}

// Backlinks: notes that @mention this one, never itself or deleted ones.
func TestBacklinks(t *testing.T) {
	s, _ := versionsService(t)
	ctx := context.Background()
	target, _ := s.CreateFromText(ctx, "Packing list", "charger", "")
	mention := func(title string) Note {
		n, _ := s.Create(ctx, "", "")
		s.Save(ctx, n.ID, title, `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"see "},{"type":"mention","attrs":{"id":"`+target.ID+`","label":"Packing list"}}]}]}`)
		return n
	}
	a := mention("Trip plan")
	b := mention("Old trip")
	s.CreateFromText(ctx, "Unrelated", "mentions nothing", "")
	s.Delete(ctx, b.ID)
	got, err := s.Backlinks(ctx, target.ID)
	if err != nil || len(got) != 1 || got[0].ID != a.ID || got[0].Title != "Trip plan" {
		t.Fatalf("backlinks: %+v %v", got, err)
	}
	if got, _ := s.Backlinks(ctx, a.ID); len(got) != 0 {
		t.Fatalf("a note that nothing mentions: %+v", got)
	}
}
