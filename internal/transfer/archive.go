// Package transfer moves a user's data in and out of thynote: full backups
// (one .zip with the database and media files, restorable), and Markdown
// export and import (folders of .md files, readable by any other app).
package transfer

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	dbEntry    = "thynote.db"
	manifest   = "thynote-backup.json"
	pendingDir = "restore-pending"
)

// folders are what a backup holds besides the database, with the only file
// names each may contain, so a backup can't write anything else into them.
var folders = map[string]*regexp.Regexp{
	"media":  regexp.MustCompile(`^[0-9a-f]{64}(\.[a-z0-9]{1,10})?$`), // internal/media, named by content
	"locked": regexp.MustCompile(`^[0-9a-f]{32}$`),                    // internal/vault, encrypted
}

type info struct {
	App     string `json:"app"`
	Created string `json:"created"`
	Notes   int    `json:"notes"`
}

// Backup writes everything to one .zip at out: a consistent copy of the
// database (VACUUM INTO, safe while the app runs) and every file beside it.
// Locked notes and their files go in as they are: encrypted.
func Backup(ctx context.Context, db *sql.DB, dataDir, out string) error {
	tmpDir, err := os.MkdirTemp("", "thynote-backup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	snap := filepath.Join(tmpDir, dbEntry)
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, snap); err != nil {
		return fmt.Errorf("copy the database: %w", err)
	}
	var notes int
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM notes WHERE deleted_at IS NULL`).Scan(&notes)

	part := out + ".part"
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	defer os.Remove(part) // no-op after the rename
	zw := zip.NewWriter(f)
	err = func() error {
		meta, _ := json.MarshalIndent(info{App: "thynote", Created: time.Now().Format(time.RFC3339), Notes: notes}, "", "  ")
		if w, err := zw.Create(manifest); err != nil {
			return err
		} else if _, err := w.Write(meta); err != nil {
			return err
		}
		if err := addFile(zw, dbEntry, snap); err != nil {
			return err
		}
		for folder, valid := range folders {
			entries, err := os.ReadDir(filepath.Join(dataDir, folder))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			for _, e := range entries {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if e.Type().IsRegular() && valid.MatchString(e.Name()) {
					if err := addFile(zw, folder+"/"+e.Name(), filepath.Join(dataDir, folder, e.Name())); err != nil {
						return err
					}
				}
			}
		}
		return zw.Close()
	}()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(part, out)
}

func addFile(zw *zip.Writer, name, src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, in)
	return err
}

// StageRestore checks a backup and unpacks it next to the database, to be
// swapped in on the next launch (ApplyPendingRestore): a database in use
// can't be replaced safely. It reports when the backup was made.
func StageRestore(zipPath, dataDir string) (created string, err error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", errors.New("that file isn't a thynote backup")
	}
	defer zr.Close()
	var meta info
	hasDB := false
	for _, f := range zr.File {
		switch {
		case f.Name == manifest:
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			err = json.NewDecoder(io.LimitReader(rc, 1<<16)).Decode(&meta)
			rc.Close()
			if err != nil {
				return "", errors.New("that file isn't a thynote backup")
			}
		case f.Name == dbEntry:
			hasDB = true
		}
	}
	if meta.App != "thynote" || !hasDB {
		return "", errors.New("that file isn't a thynote backup")
	}

	dir := filepath.Join(dataDir, pendingDir)
	os.RemoveAll(dir)
	for folder := range folders {
		if err := os.MkdirAll(filepath.Join(dir, folder), 0o700); err != nil {
			return "", err
		}
	}
	for _, f := range zr.File {
		var dst string
		folder, name, _ := strings.Cut(f.Name, "/")
		if f.Name == dbEntry {
			dst = filepath.Join(dir, dbEntry)
		} else if valid := folders[folder]; valid != nil && valid.MatchString(name) {
			dst = filepath.Join(dir, folder, name)
		} else {
			continue // anything else is ignored, never written
		}
		if err := extract(f, dst); err != nil {
			os.RemoveAll(dir)
			return "", err
		}
	}
	if !isSQLite(filepath.Join(dir, dbEntry)) {
		os.RemoveAll(dir)
		return "", errors.New("the backup's database is damaged")
	}
	return meta.Created, nil
}

func extract(f *zip.File, dst string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func isSQLite(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 16)
	_, err = io.ReadFull(f, head)
	return err == nil && string(head) == "SQLite format 3\x00"
}

// PendingRestore reports whether a staged restore waits for the next launch.
func PendingRestore(dbPath string) bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(dbPath), pendingDir, dbEntry))
	return err == nil
}

// ApplyPendingRestore swaps a staged backup in. It runs before the database
// is opened. The current database is kept beside it as
// thynote.db.before-restore-<time>, so nothing is ever lost; files
// are merged (named by their content or at random, so nothing collides).
func ApplyPendingRestore(dbPath string) (bool, error) {
	dataDir := filepath.Dir(dbPath)
	dir := filepath.Join(dataDir, pendingDir)
	staged := filepath.Join(dir, dbEntry)
	if _, err := os.Stat(staged); err != nil {
		return false, nil
	}
	stamp := time.Now().Format("2006-01-02-150405")
	for _, suffix := range []string{"", "-wal", "-shm"} {
		cur := dbPath + suffix
		if _, err := os.Stat(cur); err == nil {
			if err := os.Rename(cur, dbPath+".before-restore-"+stamp+suffix); err != nil {
				return false, err
			}
		}
	}
	if err := os.Rename(staged, dbPath); err != nil {
		return false, err
	}
	for folder := range folders {
		to := filepath.Join(dataDir, folder)
		os.MkdirAll(to, 0o700)
		entries, err := os.ReadDir(filepath.Join(dir, folder))
		if err != nil {
			continue // staged by an older version, without this folder
		}
		for _, e := range entries {
			dst := filepath.Join(to, e.Name())
			if _, err := os.Stat(dst); err == nil {
				continue
			}
			os.Rename(filepath.Join(dir, folder, e.Name()), dst)
		}
	}
	return true, os.RemoveAll(dir)
}
