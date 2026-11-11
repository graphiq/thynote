package media

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUploadServeAndDedupe(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler(nil)
	upload := func(name, body string) Saved {
		req := httptest.NewRequest(http.MethodPost, "/media", strings.NewReader(body))
		req.Header.Set("X-Filename", name)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("upload: %d %s", rec.Code, rec.Body)
		}
		var out Saved
		json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	a := upload("Photo.PNG", "pixels")
	b := upload("copy.png", "pixels")
	if a.Src != b.Src || a.Kind != "image" || !strings.HasSuffix(a.Src, ".png") {
		t.Fatalf("dedupe/kind: %+v %+v", a, b)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, a.Src, nil))
	if rec.Code != 200 || rec.Body.String() != "pixels" {
		t.Fatalf("serve: %d %q", rec.Code, rec.Body)
	}
	if upload("clip.mp4", "v").Kind != "video" || upload("x.weird$ext", "f").Kind != "file" {
		t.Fatal("kinds")
	}
}

func TestRejectsPathsOutsideTheFolder(t *testing.T) {
	s, _ := New(t.TempDir())
	for _, bad := range []string{"/media/../thynote.db", "/media/abc.png", "/media/" + strings.Repeat("a", 64) + "/../x"} {
		if _, ok := s.Path(bad); ok {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestSweepKeepsReferencedAndFreshFiles(t *testing.T) {
	dir := t.TempDir()
	s, _ := New(dir)
	save := func(name, body string, age time.Duration) string {
		out, err := s.Save(name, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		path, _ := s.Path(out.Src)
		old := time.Now().Add(-age)
		os.Chtimes(path, old, old)
		return strings.TrimPrefix(out.Src, "/media/")
	}
	used := save("used.png", "a", 48*time.Hour)
	unused := save("unused.png", "b", 48*time.Hour)
	fresh := save("fresh.png", "c", time.Minute) // dropped moments ago, note not saved yet
	crashed := filepath.Join(dir, "upload-123")
	os.WriteFile(crashed, []byte("partial"), 0o600)
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(crashed, old, old)

	refs := map[string]bool{}
	for _, f := range Refs(`{"attrs":{"src":"/media/` + used + `"}}`) {
		refs[f] = true
	}
	res, err := s.Sweep(refs, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	exists := func(f string) bool { _, err := os.Stat(filepath.Join(dir, f)); return err == nil }
	if !exists(used) || !exists(fresh) || exists(unused) || exists("upload-123") || res.Files != 2 {
		t.Fatalf("used=%v fresh=%v unused=%v crashed=%v res=%+v", exists(used), exists(fresh), exists(unused), exists("upload-123"), res)
	}

	// Dropping the same content again revives an unreferenced file.
	again := save("unused.png", "b", 48*time.Hour)
	s.Save("again.png", strings.NewReader("b"))
	if res, _ := s.Sweep(map[string]bool{}, time.Hour); exists(again) == false || res.Files != 1 {
		t.Fatalf("re-dropped file swept: %+v", res)
	}
}
