package vault

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"thynote/internal/media"
	"thynote/internal/notes"
)

// Locked says how locking a note went.
type Locked struct {
	// StillPlain counts its files that another note shows too, so they also
	// stay where they were, unencrypted.
	StillPlain int `json:"stillPlain"`
}

// task is a row of tasks found in a locked note's text.
type task struct {
	ID          string  `json:"id"`
	Fingerprint string  `json:"fp"`
	Text        string  `json:"text"`
	DueAt       *int64  `json:"due,omitempty"`
	HasTime     bool    `json:"hasTime,omitempty"`
	Done        bool    `json:"done,omitempty"`
	Source      string  `json:"source"`
	SourceLine  *string `json:"line,omitempty"`
	CreatedAt   int64   `json:"created"`
	UpdatedAt   int64   `json:"updated"`
}

const derivedTasks = `source IN ('extracted', 'suggested', 'dismissed')`

// plainNote is everything a note says, as stored before it's locked.
type plainNote struct {
	content
	versions []notes.Version
}

func (p plainNote) bodies() []string {
	out := []string{p.Body}
	for _, ver := range p.versions {
		out = append(out, ver.Body)
	}
	return out
}

// same ignores the tasks: they're read again, in the transaction.
func (p plainNote) same(q plainNote) bool {
	if p.Title != q.Title || p.Body != q.Body || len(p.versions) != len(q.versions) {
		return false
	}
	for i := range p.versions {
		if p.versions[i].ID != q.versions[i].ID {
			return false
		}
	}
	return true
}

func readPlain(ctx context.Context, q querier, id string) (plainNote, error) {
	var p plainNote
	if err := q.QueryRowContext(ctx, `SELECT title, body FROM notes WHERE id = ?`, id).Scan(&p.Title, &p.Body); err != nil {
		return p, err
	}
	rows, err := q.QueryContext(ctx,
		`SELECT id, title, body, reason, created_at FROM note_versions WHERE note_id = ? ORDER BY created_at DESC, id`, id)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var ver notes.Version
		var packed []byte
		if err := rows.Scan(&ver.ID, &ver.Title, &packed, &ver.Reason, &ver.CreatedAt); err != nil {
			return p, err
		}
		if ver.Body, err = notes.UnpackBody(packed); err != nil {
			return p, err
		}
		p.versions = append(p.versions, ver)
	}
	if err := rows.Err(); err != nil {
		return p, err
	}
	rows.Close()

	rows, err = q.QueryContext(ctx,
		`SELECT id, fingerprint, text, due_at, has_time, done, source, source_line, created_at, updated_at
		 FROM tasks WHERE note_id = ? AND `+derivedTasks, id)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var t task
		if err := rows.Scan(&t.ID, &t.Fingerprint, &t.Text, &t.DueAt, &t.HasTime, &t.Done, &t.Source, &t.SourceLine, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return p, err
		}
		p.Tasks = append(p.Tasks, t)
	}
	return p, rows.Err()
}

// Lock encrypts a note. Its files are encrypted and checked first; then, in
// one transaction, everything readable about it is replaced by the encrypted
// form. A crash at any point leaves the note whole, either way.
func (v *Vault) Lock(ctx context.Context, id string) (Locked, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	var res Locked
	if n, err := v.notes.Get(ctx, id); err != nil {
		return res, err
	} else if n.Locked {
		return res, nil
	}
	vk, err := v.vaultKey()
	if err != nil {
		return res, err
	}
	defer clear(vk)
	noteKey := random(keySize)

	sealed := map[string]string{} // media file → its sealed name
	done := false
	defer func() {
		if !done {
			for _, name := range sealed {
				os.Remove(filepath.Join(v.dir, name))
			}
		}
	}()

	var p plainNote
	var mentions []string
	for try := 0; ; try++ {
		if p, err = readPlain(ctx, v.db, id); err != nil {
			return res, err
		}
		if err := v.sealMedia(noteKey, p, sealed); err != nil {
			return res, err
		}
		if mentions, err = v.commitLock(ctx, id, vk, noteKey, p, sealed); err == nil {
			break
		}
		if !errors.Is(err, errChanged) || try == 4 {
			return res, err
		}
	}
	done = true

	res.StillPlain = v.dropPlainFiles(ctx, sealed)
	for _, other := range mentions {
		v.notes.Changed(other)
	}
	v.notes.Changed(id)
	v.finishScrub(ctx)
	return res, nil
}

var errChanged = errors.New("the note kept changing while it was being locked; try again")

// sealMedia encrypts each file a note or its history shows, once, and reads
// it back to be sure before the original is let go.
func (v *Vault) sealMedia(noteKey []byte, p plainNote, sealed map[string]string) error {
	for _, body := range p.bodies() {
		for _, file := range media.Refs(body) {
			if sealed[file] != "" {
				continue
			}
			path, ok := v.media.Path(file)
			if !ok {
				continue
			}
			in, err := os.Open(path)
			if errors.Is(err, os.ErrNotExist) {
				continue // already missing; the note keeps showing that
			}
			if err != nil {
				return err
			}
			name, err := v.sealInto(noteKey, in)
			in.Close()
			if err != nil {
				return err
			}
			sealed[file] = name
			if !matches(filepath.Join(v.dir, name), subkey(noteKey, "file:"+name), file[:64]) {
				return errors.New("a file in this note is damaged, so it wasn't locked")
			}
		}
	}
	return nil
}

func (v *Vault) commitLock(ctx context.Context, id string, vk, noteKey []byte, p plainNote, sealed map[string]string) (mentions []string, err error) {
	tx, err := v.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	now, err := readPlain(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if !now.same(p) {
		return nil, errChanged
	}
	inVault := func(body string) string {
		return media.ReplaceRefs(body, func(ref string) string {
			if name := sealed[strings.TrimPrefix(ref, "/media/")]; name != "" {
				return sealedURL + name + filepath.Ext(ref)
			}
			return ref
		})
	}
	text, err := sealJSON(noteKey, contentOf(id), content{Title: p.Title, Body: inVault(p.Body), Tasks: now.Tasks})
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO locked_notes (note_id, key, content, locked_at) VALUES (?, ?, ?, ?)`,
		id, seal(vk, noteKey, "note key:"+id), text, v.now().UnixMilli()); err != nil {
		return nil, err
	}
	for _, name := range sealed {
		if err := addFileRow(ctx, tx, name, id); err != nil {
			return nil, err
		}
	}
	for _, ver := range p.versions {
		if err := putVersion(ctx, tx, id, noteKey, ver.ID, ver.Title, inVault(ver.Body), ver.Reason, ver.CreatedAt); err != nil {
			return nil, err
		}
	}
	for _, q := range []string{
		`UPDATE notes SET title = '', body = '', plain = '' WHERE id = ?`,
		`DELETE FROM note_versions WHERE note_id = ?`,
		`DELETE FROM chunks WHERE note_id = ?`,
		`DELETE FROM task_scans WHERE note_id = ?`,
		`DELETE FROM tasks WHERE note_id = ? AND ` + derivedTasks,
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return nil, err
		}
	}
	if mentions, err = eraseTraces(ctx, tx, id, p); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE vault SET scrub = 1`); err != nil {
		return nil, err
	}
	return mentions, tx.Commit()
}

// dropPlainFiles deletes the originals of files now sealed, and reports how
// many must stay because another note shows them.
func (v *Vault) dropPlainFiles(ctx context.Context, sealed map[string]string) (kept int) {
	if len(sealed) == 0 {
		return 0
	}
	used := map[string]bool{}
	if err := v.notes.EachBody(ctx, func(body string) {
		for _, f := range media.Refs(body) {
			used[f] = true
		}
	}); err != nil {
		return len(sealed)
	}
	for file := range sealed {
		if used[file] {
			kept++
			continue
		}
		if path, ok := v.media.Path(file); ok {
			if err := os.Remove(path); err != nil {
				log.Printf("locked notes: an original file couldn't be deleted yet: %v", err) // the media clean-up takes it
				kept++
			}
		}
	}
	return kept
}

// Remove takes the lock off: the note, its history and its files go back to
// being stored like any other's.
func (v *Vault) Remove(ctx context.Context, id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if n, err := v.notes.Get(ctx, id); err != nil {
		return err
	} else if !n.Locked {
		return nil
	}
	c, key, err := v.read(ctx, id)
	if err != nil {
		return err
	}
	versions, err := v.versions(ctx, id, key)
	if err != nil {
		return err
	}
	names, err := column(ctx, v.db, `SELECT name FROM locked_files WHERE note_id = ?`, id)
	if err != nil {
		return err
	}
	out := map[string]string{}
	var failed error
	plain := func(body string) string {
		return sealedRef.ReplaceAllStringFunc(body, func(ref string) string {
			if src, ok := out[ref]; ok {
				return src
			}
			src, err := v.saveOut(ctx, ref)
			if errors.Is(err, notes.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
				return ref // already missing
			}
			if err != nil {
				failed = err
				return ref
			}
			out[ref] = src
			return src
		})
	}
	body := plain(c.Body)
	for i := range versions {
		versions[i].Body = plain(versions[i].Body)
	}
	if failed != nil {
		return failed // nothing has changed: still locked
	}

	tx, err := v.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// First, as the database refuses text for a locked note.
	if _, err := tx.ExecContext(ctx, `DELETE FROM locked_notes WHERE note_id = ?`, id); err != nil {
		return err
	}
	// One later than it was, so sync sees that its text is back.
	if _, err := tx.ExecContext(ctx, `UPDATE notes SET title = ?, body = ?, plain = ?, updated_at = updated_at + 1 WHERE id = ?`,
		c.Title, body, notes.PlainText(body), id); err != nil {
		return err
	}
	for _, ver := range versions {
		packed, err := notes.PackBody(ver.Body)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO note_versions (id, note_id, title, body, chars, reason, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			ver.ID, id, ver.Title, packed, ver.Chars, ver.Reason, ver.CreatedAt); err != nil {
			return err
		}
	}
	for _, t := range c.Tasks {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO tasks (id, note_id, fingerprint, text, due_at, has_time, done, source, source_line, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			t.ID, id, t.Fingerprint, t.Text, t.DueAt, t.HasTime, t.Done, t.Source, t.SourceLine, t.CreatedAt, t.UpdatedAt); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	clear(v.moved)
	for _, name := range names {
		os.Remove(filepath.Join(v.dir, name)) // one left behind is swept at the next start
	}
	v.notes.Changed(id)
	return nil
}

// finishScrub wipes what deleting leaves behind: SQLite only marks old text
// as free space. The database is rewritten without it, the search index
// rebuilt, and the write-ahead log emptied. If it's interrupted, it's done at
// the next start.
func (v *Vault) finishScrub(ctx context.Context) {
	var due bool
	if v.db.QueryRowContext(ctx, `SELECT scrub FROM vault`).Scan(&due) != nil || !due {
		return
	}
	if err := v.scrub(ctx); err != nil {
		log.Printf("locked notes: old text not wiped yet, trying again at the next start: %v", err)
	}
}

func (v *Vault) scrub(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
	defer cancel()
	conn, err := v.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	for _, q := range []string{
		// Work that was under way during the lock may have put a hash back.
		clearSyncOf(`SELECT note_id FROM locked_notes`),
		`PRAGMA secure_delete = ON`,
		`VACUUM`,
		// After VACUUM, not before: it may renumber the rows the index refers to.
		`INSERT INTO notes_fts (notes_fts) VALUES ('rebuild')`,
		`UPDATE vault SET scrub = 0`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	var busy, logged, moved int
	err = conn.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logged, &moved)
	if err == nil && busy != 0 {
		err = errors.New("the database is busy")
	}
	if err != nil {
		conn.ExecContext(ctx, `UPDATE vault SET scrub = 1`)
	}
	return err
}
