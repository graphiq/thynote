package vault

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"thynote/internal/notes"
)

// content is what a locked note hides.
type content struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	// Tasks found in its text, put back when the lock is removed so that
	// ones ticked off stay ticked off.
	Tasks []task `json:"tasks,omitempty"`
}

// version is a kept state of a locked note.
type version struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Chars int    `json:"chars"`
}

func contentOf(noteID string) string            { return "content:" + noteID }
func versionOf(noteID, versionID string) string { return "version:" + noteID + ":" + versionID }

// sealJSON packs and encrypts a value; its size says roughly how long it is.
func sealJSON(noteKey []byte, what string, v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	z, err := notes.PackBody(string(raw))
	if err != nil {
		return nil, err
	}
	return seal(subkey(noteKey, "text"), z, what), nil
}

func openJSON(noteKey, sealed []byte, what string, v any) error {
	z, err := open(subkey(noteKey, "text"), sealed, what)
	if err != nil {
		return err
	}
	raw, err := notes.UnpackBody(z)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), v)
}

// holds says whether a note is locked.
func (v *Vault) holds(ctx context.Context, id string) (bool, error) {
	var yes bool
	err := v.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM locked_notes WHERE note_id = ?)`, id).Scan(&yes)
	return yes, err
}

// noteKey is a locked note's own key, while the vault is open.
func (v *Vault) noteKey(ctx context.Context, id string) ([]byte, error) {
	vk, err := v.vaultKey()
	if err != nil {
		return nil, err
	}
	defer clear(vk)
	var sealed []byte
	err = v.db.QueryRowContext(ctx, `SELECT key FROM locked_notes WHERE note_id = ?`, id).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notes.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return open(vk, sealed, "note key:"+id)
}

func (v *Vault) read(ctx context.Context, id string) (content, []byte, error) {
	var c content
	key, err := v.noteKey(ctx, id)
	if err != nil {
		return c, nil, err
	}
	var sealed []byte
	if err := v.db.QueryRowContext(ctx, `SELECT content FROM locked_notes WHERE note_id = ?`, id).Scan(&sealed); err != nil {
		return c, nil, err
	}
	return c, key, openJSON(key, sealed, contentOf(id), &c)
}

// Get reads a note. A locked one comes back with its text while the vault is
// open (Open is set), and without it otherwise.
func (v *Vault) Get(ctx context.Context, id string) (notes.Note, error) {
	n, err := v.notes.Get(ctx, id)
	return v.fill(ctx, n, err)
}

// GetTrashed reads a deleted note, like Get.
func (v *Vault) GetTrashed(ctx context.Context, id string) (notes.Note, error) {
	n, err := v.notes.GetTrashed(ctx, id)
	return v.fill(ctx, n, err)
}

func (v *Vault) fill(ctx context.Context, n notes.Note, err error) (notes.Note, error) {
	if err != nil || !n.Locked {
		return n, err
	}
	c, _, err := v.read(ctx, n.ID)
	if errors.Is(err, ErrClosed) {
		return n, nil
	}
	if err != nil {
		return n, err
	}
	n.Title, n.Body, n.Plain, n.Open = c.Title, c.Body, notes.PlainText(c.Body), true
	return n, nil
}

// Titles is the real title of every locked note, while the vault is open.
func (v *Vault) Titles(ctx context.Context) (map[string]string, error) {
	out := map[string]string{}
	ids, err := v.lockedIDs(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		c, _, err := v.read(ctx, id)
		if errors.Is(err, ErrClosed) {
			return map[string]string{}, nil
		}
		if err == nil { // one damaged note mustn't hide the others' titles
			out[id] = c.Title
		}
	}
	return out, nil
}

func (v *Vault) lockedIDs(ctx context.Context) ([]string, error) {
	return column(ctx, v.db, `SELECT note_id FROM locked_notes`)
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func column(ctx context.Context, q querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Save stores a note's title and text, encrypted if it's locked.
func (v *Vault) Save(ctx context.Context, id, title, body string) (int64, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	locked, err := v.holds(ctx, id)
	if err != nil {
		return 0, err
	}
	if !locked {
		// A picture pasted here from a locked note is now this note's own.
		return v.notes.Save(ctx, id, title, v.bringOut(ctx, body))
	}
	return v.save(ctx, id, title, body, notes.ReasonEdit)
}

func (v *Vault) save(ctx context.Context, id, title, body, reason string) (int64, error) {
	old, key, err := v.read(ctx, id)
	if err != nil {
		return 0, err
	}
	if body, err = v.takeIn(ctx, id, key, body); err != nil {
		return 0, err
	}
	if old.Title == title && old.Body == body {
		var at int64
		err := v.db.QueryRowContext(ctx, `SELECT updated_at FROM notes WHERE id = ?`, id).Scan(&at)
		return at, err
	}
	sealed, err := sealJSON(key, contentOf(id), content{Title: title, Body: body, Tasks: old.Tasks})
	if err != nil {
		return 0, err
	}
	tx, err := v.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := v.now()
	if err := v.keepVersion(ctx, tx, id, key, old, reason, now); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE locked_notes SET content = ? WHERE note_id = ?`, sealed, id); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE notes SET updated_at = ? WHERE id = ? AND deleted_at IS NULL`, now.UnixMilli(), id)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, notes.ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	v.notes.Changed(id)
	return now.UnixMilli(), nil
}

// keepVersion follows the same rules as unlocked notes (notes/versions.go):
// one version per stretch of editing, and always one before a restore.
func (v *Vault) keepVersion(ctx context.Context, tx *sql.Tx, id string, key []byte, old content, reason string, now time.Time) error {
	if reason == notes.ReasonEdit {
		if old.Title == "" && notes.PlainText(old.Body) == "" {
			return nil
		}
		var last sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT MAX(created_at) FROM locked_versions WHERE note_id = ?`, id).Scan(&last); err != nil {
			return err
		}
		if last.Valid && now.Sub(time.UnixMilli(last.Int64)) < notes.VersionGap {
			return nil
		}
	}
	if err := putVersion(ctx, tx, id, key, uuid.Must(uuid.NewV7()).String(), old.Title, old.Body, reason, now.UnixMilli()); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx,
		`DELETE FROM locked_versions WHERE note_id = ? AND id NOT IN
		   (SELECT id FROM locked_versions WHERE note_id = ? ORDER BY created_at DESC LIMIT ?)`, id, id, notes.MaxVersions)
	return err
}

func putVersion(ctx context.Context, tx *sql.Tx, noteID string, key []byte, id, title, body, reason string, at int64) error {
	sealed, err := sealJSON(key, versionOf(noteID, id),
		version{Title: title, Body: body, Chars: utf8.RuneCountInString(notes.PlainText(body))})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO locked_versions (id, note_id, content, reason, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, noteID, sealed, reason, at)
	return err
}

// versions reads a locked note's history, newest first, text included.
func (v *Vault) versions(ctx context.Context, id string, key []byte) ([]notes.Version, error) {
	rows, err := v.db.QueryContext(ctx,
		`SELECT id, content, reason, created_at FROM locked_versions WHERE note_id = ? ORDER BY created_at DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notes.Version
	for rows.Next() {
		var sealed []byte
		var n notes.Version
		if err := rows.Scan(&n.ID, &sealed, &n.Reason, &n.CreatedAt); err != nil {
			return nil, err
		}
		var c version
		if err := openJSON(key, sealed, versionOf(id, n.ID), &c); err != nil {
			return nil, err
		}
		n.Title, n.Body, n.Chars = c.Title, c.Body, c.Chars
		out = append(out, n)
	}
	return out, rows.Err()
}

// Versions lists a note's kept versions, newest first.
func (v *Vault) Versions(ctx context.Context, id string) ([]notes.Version, error) {
	if locked, err := v.holds(ctx, id); err != nil || !locked {
		if err != nil {
			return nil, err
		}
		return v.notes.Versions(ctx, id)
	}
	key, err := v.noteKey(ctx, id)
	if err != nil {
		return nil, err
	}
	return v.versions(ctx, id, key)
}

// GetVersion reads one version, body included.
func (v *Vault) GetVersion(ctx context.Context, noteID, versionID string) (notes.Version, error) {
	if locked, err := v.holds(ctx, noteID); err != nil || !locked {
		if err != nil {
			return notes.Version{}, err
		}
		return v.notes.GetVersion(ctx, noteID, versionID)
	}
	list, err := v.Versions(ctx, noteID)
	if err != nil {
		return notes.Version{}, err
	}
	for _, ver := range list {
		if ver.ID == versionID {
			return ver, nil
		}
	}
	return notes.Version{}, notes.ErrNotFound
}

// RestoreVersion puts an older version back, keeping the current state.
func (v *Vault) RestoreVersion(ctx context.Context, noteID, versionID string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if locked, err := v.holds(ctx, noteID); err != nil || !locked {
		if err != nil {
			return err
		}
		return v.notes.RestoreVersion(ctx, noteID, versionID)
	}
	ver, err := v.GetVersion(ctx, noteID, versionID)
	if err != nil {
		return err
	}
	_, err = v.save(ctx, noteID, ver.Title, ver.Body, notes.ReasonRestore)
	return err
}
