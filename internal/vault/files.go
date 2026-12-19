package vault

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"thynote/internal/media"
	"thynote/internal/notes"
)

// A locked note's files are shown from /sealed/<name>.<ext>. The name on disk
// is random and has no extension, so the folder tells nothing.
const sealedURL = "/sealed/"

var (
	sealedRef  = regexp.MustCompile(`/sealed/([0-9a-f]{32})(\.[a-z0-9]{1,10})?`)
	sealedName = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

const unfinished = "sealing-" // files being written; a leftover is from a crash

// sealInto encrypts r into a new file of the note's and returns its name. It
// is on disk for good when this returns, so the original may then go.
func (v *Vault) sealInto(noteKey []byte, r io.Reader) (string, error) {
	tmp, err := os.CreateTemp(v.dir, unfinished+"*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	name := hex.EncodeToString(random(16))
	err = sealFile(tmp, r, subkey(noteKey, "file:"+name))
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	return name, os.Rename(tmp.Name(), filepath.Join(v.dir, name))
}

// openFile decrypts one sealed file, and says whose it is.
func (v *Vault) openFile(ctx context.Context, name string) (f *sealedFile, noteID string, err error) {
	err = v.db.QueryRowContext(ctx, `SELECT note_id FROM locked_files WHERE name = ?`, name).Scan(&noteID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", notes.ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	key, err := v.noteKey(ctx, noteID)
	if err != nil {
		return nil, "", err
	}
	f, err = openSealedFile(filepath.Join(v.dir, name), subkey(key, "file:"+name))
	return f, noteID, err
}

func addFileRow(ctx context.Context, q querier, name, noteID string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO locked_files (name, note_id) VALUES (?, ?)`, name, noteID)
	return err
}

// AddFile stores a file dropped into a note. For a locked one it's encrypted
// on the way in: the original never touches thynote's folder.
func (v *Vault) AddFile(ctx context.Context, noteID, name string, r io.Reader) (media.Saved, error) {
	locked, err := v.holds(ctx, noteID)
	if err != nil {
		return media.Saved{}, err
	}
	if !locked {
		return v.media.Save(name, r)
	}
	key, err := v.noteKey(ctx, noteID)
	if err != nil {
		return media.Saved{}, err
	}
	in := &counter{r: io.LimitReader(r, media.MaxSize+1)}
	file, err := v.sealInto(key, in)
	if err != nil {
		return media.Saved{}, err
	}
	if in.n > media.MaxSize {
		os.Remove(filepath.Join(v.dir, file))
		return media.Saved{}, media.ErrTooLarge
	}
	if err := addFileRow(ctx, v.db, file, noteID); err != nil {
		os.Remove(filepath.Join(v.dir, file))
		return media.Saved{}, err
	}
	src := sealedURL + file + media.Ext(name)
	return media.Saved{Src: src, Kind: media.Kind(src), Name: filepath.Base(name), Size: in.n}, nil
}

type counter struct {
	r io.Reader
	n int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// takeIn gives a locked note its own sealed copy of every file its text
// shows that isn't already one: pasted from another note, say.
func (v *Vault) takeIn(ctx context.Context, id string, key []byte, body string) (string, error) {
	var failed error
	take := func(ref string, open func() (io.ReadCloser, error), ext string) string {
		if src, ok := v.moved[id+ref]; ok {
			return src
		}
		in, err := open()
		if err != nil {
			return ref // it's gone already: shown as missing, as before
		}
		defer in.Close()
		name, err := v.sealInto(key, in)
		if err == nil {
			err = addFileRow(ctx, v.db, name, id)
		}
		if err != nil {
			failed = err
			return ref
		}
		v.moved[id+ref] = sealedURL + name + ext
		return v.moved[id+ref]
	}
	body = media.ReplaceRefs(body, func(ref string) string {
		path, _ := v.media.Path(ref)
		return take(ref, func() (io.ReadCloser, error) { return os.Open(path) }, filepath.Ext(ref))
	})
	body = sealedRef.ReplaceAllStringFunc(body, func(ref string) string {
		name := sealedRef.FindStringSubmatch(ref)[1]
		var owner string
		if v.db.QueryRowContext(ctx, `SELECT note_id FROM locked_files WHERE name = ?`, name).Scan(&owner) == nil && owner == id {
			return ref
		}
		return take(ref, func() (io.ReadCloser, error) { f, _, err := v.openFile(ctx, name); return f, err }, filepath.Ext(ref))
	})
	return body, failed
}

// bringOut is the reverse, for text going to a note that isn't locked: files
// it shows from a locked one become ordinary files. What can't be decrypted
// now is left as it is.
func (v *Vault) bringOut(ctx context.Context, body string) string {
	if !strings.Contains(body, sealedURL) {
		return body
	}
	return sealedRef.ReplaceAllStringFunc(body, func(ref string) string {
		if src, ok := v.moved["out:"+ref]; ok {
			return src
		}
		src, err := v.saveOut(ctx, ref)
		if err != nil {
			return ref
		}
		v.moved["out:"+ref] = src
		return src
	})
}

func (v *Vault) saveOut(ctx context.Context, ref string) (string, error) {
	f, _, err := v.openFile(ctx, sealedRef.FindStringSubmatch(ref)[1])
	if err != nil {
		return "", err
	}
	defer f.Close()
	saved, err := v.media.Save("file"+filepath.Ext(ref), f)
	return saved.Src, err
}

// matches checks a sealed copy against the original's content hash.
func matches(path string, key []byte, sum string) bool {
	f, err := openSealedFile(path, key)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && hex.EncodeToString(h.Sum(nil)) == sum
}

// Handler shows sealed files while the vault is open (with ranges, so a video
// can seek), and takes files dropped into a note: POST /media?note=<id>, with
// the rest as media.Store.Handler has it. Everything else goes to next.
func (v *Vault) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		noteID := r.URL.Query().Get("note")
		switch {
		case strings.HasPrefix(r.URL.Path, sealedURL):
			v.serve(w, r)
		case r.Method == http.MethodPost && r.URL.Path == "/media" && noteID != "":
			name, err := url.PathUnescape(r.Header.Get("X-Filename"))
			if err != nil {
				name = "file"
			}
			saved, err := v.AddFile(r.Context(), noteID, name, r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(saved)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func (v *Vault) serve(w http.ResponseWriter, r *http.Request) {
	m := sealedRef.FindStringSubmatch(r.URL.Path)
	if m == nil || m[0] != r.URL.Path || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	f, _, err := v.openFile(r.Context(), m[1])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	v.Touch()                                   // watching a video is using the app
	w.Header().Set("Cache-Control", "no-store") // never a copy in the browser's cache
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "file"+m[2], time.Time{}, f)
}

// OpenFile decrypts a file by its address, for reading.
func (v *Vault) OpenFile(ctx context.Context, src string) (io.ReadCloser, error) {
	m := sealedRef.FindStringSubmatch(src)
	if m == nil {
		return nil, notes.ErrNotFound
	}
	f, _, err := v.openFile(ctx, m[1])
	if err != nil {
		return nil, err
	}
	return f, nil
}

// OpenCopy decrypts a file to a plain copy another app can open, and returns
// where it is. Copies are deleted when the vault closes.
func (v *Vault) OpenCopy(ctx context.Context, src string) (string, error) {
	m := sealedRef.FindStringSubmatch(src)
	if m == nil {
		return "", notes.ErrNotFound
	}
	f, _, err := v.openFile(ctx, m[1])
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := os.MkdirAll(v.plain, 0o700); err != nil {
		return "", err
	}
	out, err := os.Create(filepath.Join(v.plain, m[1]+m[2]))
	if err != nil {
		return "", err
	}
	_, err = io.Copy(out, f)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return out.Name(), err
}

// IsSealed says whether a file's address is a locked note's.
func IsSealed(src string) bool { return strings.HasPrefix(src, sealedURL) }

func (v *Vault) clearOpened() {
	if err := os.RemoveAll(v.plain); err != nil {
		log.Printf("locked notes: a decrypted copy is still in use: %v", err) // tried again at the next start
	}
}

// tidy drops files a locked note no longer shows, its history included. Only
// possible once unlocked, as the text says which those are; and only files
// from before then, so one being added now is safe.
func (v *Vault) tidy(ctx context.Context) {
	v.mu.Lock()
	defer v.mu.Unlock()
	ids, err := v.lockedIDs(ctx)
	if err != nil {
		return
	}
	for _, id := range ids {
		files, err := column(ctx, v.db, `SELECT name FROM locked_files WHERE note_id = ?`, id)
		if err != nil || len(files) == 0 {
			continue
		}
		c, key, err := v.read(ctx, id)
		if err != nil {
			continue
		}
		vers, err := v.versions(ctx, id, key)
		if err != nil {
			continue // without the whole picture, drop nothing
		}
		shown := c.Body
		for _, ver := range vers {
			shown += ver.Body
		}
		for _, name := range files {
			fi, err := os.Stat(filepath.Join(v.dir, name))
			if strings.Contains(shown, name) || (err == nil && v.now().Sub(fi.ModTime()) < time.Hour) {
				continue
			}
			if _, err := v.db.ExecContext(ctx, `DELETE FROM locked_files WHERE name = ?`, name); err == nil {
				os.Remove(filepath.Join(v.dir, name))
			}
		}
	}
}

// sweep deletes sealed files that belong to no note any more. Never while a
// database from before a restore is around: it may still need them.
func (v *Vault) sweep(ctx context.Context) {
	if old, _ := filepath.Glob(filepath.Join(filepath.Dir(v.dir), "*.before-restore-*")); len(old) > 0 {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	entries, err := os.ReadDir(v.dir)
	if err != nil {
		return
	}
	rows, err := column(ctx, v.db, `SELECT name FROM locked_files`)
	if err != nil {
		return
	}
	used := map[string]bool{}
	for _, name := range rows {
		used[name] = true
	}
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, unfinished) || (sealedName.MatchString(n) && !used[n]) {
			if fi, err := e.Info(); err == nil && v.now().Sub(fi.ModTime()) > time.Minute {
				os.Remove(filepath.Join(v.dir, n))
			}
		}
	}
}
