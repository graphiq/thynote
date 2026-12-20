// Package media stores files dropped into notes (images, video, audio,
// anything else) next to the database, and serves them to the editor.
//
// Files are content-addressed (sha256 + extension), so dropping the same
// image twice stores it once, and a name can never point outside the
// folder. Notes reference files by URL: /media/<hash>.<ext>.
package media

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// MaxSize caps a single upload. Notes aren't a video archive, but a
// lecture recording should fit.
const MaxSize = 2 << 30 // 2 GB

var ErrTooLarge = errors.New("file is larger than 2 GB")

const prefix = "/media/"

var validName = regexp.MustCompile(`^[0-9a-f]{64}(\.[a-z0-9]{1,10})?$`)

type Store struct{ dir string }

func New(dir string) (*Store, error) {
	return &Store{dir: dir}, os.MkdirAll(dir, 0o700)
}

// Saved describes a stored file for the editor.
type Saved struct {
	Src  string `json:"src"`
	Kind string `json:"kind"` // image | video | audio | file
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Save streams r to disk, hashing as it goes, and returns where it lives.
func (s *Store) Save(name string, r io.Reader) (Saved, error) {
	tmp, err := os.CreateTemp(s.dir, "upload-*")
	if err != nil {
		return Saved{}, err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, MaxSize+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return Saved{}, err
	}
	if n > MaxSize {
		return Saved{}, ErrTooLarge
	}
	file := hex.EncodeToString(h.Sum(nil)) + Ext(name)
	dst := filepath.Join(s.dir, file)
	if _, err := os.Stat(dst); err != nil { // new content
		if err := os.Rename(tmp.Name(), dst); err != nil {
			return Saved{}, err
		}
	} else {
		// Same content again: refresh its time so a sweep treats it as
		// freshly added, even if an old copy had become unreferenced.
		now := time.Now()
		os.Chtimes(dst, now, now)
	}
	return Saved{Src: prefix + file, Kind: Kind(file), Name: filepath.Base(name), Size: n}, nil
}

// Path resolves a /media/ URL (or bare file name) to a file on disk.
func (s *Store) Path(src string) (string, bool) {
	file := strings.TrimPrefix(src, prefix)
	if !validName.MatchString(file) {
		return "", false
	}
	return filepath.Join(s.dir, file), true
}

// Kind classifies by extension, which is all the editor needs.
func Kind(file string) string {
	t := mime.TypeByExtension(filepath.Ext(file))
	switch {
	case strings.HasPrefix(t, "image/"):
		return "image"
	case strings.HasPrefix(t, "video/"):
		return "video"
	case strings.HasPrefix(t, "audio/"):
		return "audio"
	}
	return "file"
}

// Ext is a file name's extension, if it's one that can be kept.
func Ext(name string) string {
	e := strings.ToLower(filepath.Ext(name))
	if len(e) < 2 || len(e) > 11 || strings.ContainsAny(e[1:], `./\ `) {
		return ""
	}
	for _, c := range e[1:] {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return ""
		}
	}
	return e
}

// Handler serves GET /media/<file> (with range support, so video can seek)
// and accepts POST /media with the raw file as the body and its name in
// the X-Filename header. Streaming over HTTP keeps large files out of the
// JSON bridge.
func (s *Store) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/media") {
			if next != nil {
				next.ServeHTTP(w, r)
			} else {
				http.NotFound(w, r)
			}
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			path, ok := s.Path(r.URL.Path)
			if !ok {
				http.NotFound(w, r)
				return
			}
			// Read from disk each time: the browser's cache would keep a copy
			// of a file after its note is locked or deleted.
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			http.ServeFile(w, r, path)
		case http.MethodPost:
			name, err := url.PathUnescape(r.Header.Get("X-Filename")) // headers are ASCII; the name is percent-encoded
			if err != nil {
				name = "file"
			}
			saved, err := s.Save(name, http.MaxBytesReader(w, r.Body, MaxSize))
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(saved)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
}
