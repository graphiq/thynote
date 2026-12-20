package notes

import (
	"bytes"
	"compress/flate"
	"context"
	"database/sql"
	"errors"
	"io"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Version history. Saves happen every 600 ms while typing, so a version is
// not a save: Save keeps the note as it was before a burst of editing, at
// most once per VersionGap, plus one before every assistant edit and every
// restore. Each note keeps its newest MaxVersions.
const (
	MaxVersions = 20
	VersionGap  = 10 * time.Minute
)

// Why a version was kept.
const (
	ReasonEdit      = "edit"      // before you started editing again
	ReasonAssistant = "assistant" // before the assistant changed the note
	ReasonRestore   = "restore"   // before an older version was restored
	ReasonSync      = "sync"      // before another computer's edit replaced it
	ReasonConflict  = "conflict"  // edited on two computers; the other edit won
)

// Version is one kept state of a note. Body is filled only by GetVersion.
type Version struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Chars     int    `json:"chars"`
	Reason    string `json:"reason"`
	CreatedAt int64  `json:"createdAt"`
	Body      string `json:"-"`
}

type reasonKey struct{}

// ByAssistant marks writes made under ctx as the assistant's: the note is
// always versioned first, whatever the gap since the last version.
func ByAssistant(ctx context.Context) context.Context {
	return context.WithValue(ctx, reasonKey{}, ReasonAssistant)
}

func reasonOf(ctx context.Context) string {
	r, _ := ctx.Value(reasonKey{}).(string)
	return r
}

// keepVersion is called by Save before it writes title and body. It keeps
// the note as stored now when a version is due and the content changes.
func (s *Service) keepVersion(ctx context.Context, id, title, body, reason string) error {
	if _, arrived := s.justSynced.LoadAndDelete(id); arrived {
		// An open editor may be saving text older than what just arrived.
		if old, err := s.Get(ctx, id); err == nil && (old.Title != title || old.Body != body) {
			return s.insertVersion(ctx, id, old, ReasonSync, s.now())
		}
	}
	var lastAt int64
	var lastReason string
	err := s.db.QueryRowContext(ctx,
		`SELECT created_at, reason FROM note_versions WHERE note_id = ? ORDER BY created_at DESC LIMIT 1`, id).
		Scan(&lastAt, &lastReason)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	now := s.now()
	if err == nil {
		since := now.Sub(time.UnixMilli(lastAt))
		switch {
		case reason == ReasonEdit && since < VersionGap:
			return nil // still the same stretch of editing (checked first: autosave is frequent)
		case reason != ReasonEdit && lastReason == reason && since < time.Minute:
			return nil // one request's several edits keep one version
		}
	}
	old, err := s.Get(ctx, id)
	if err != nil {
		return nil // Save reports a missing note itself
	}
	if old.Title == title && old.Body == body {
		return nil
	}
	if PlainText(old.Body) == "" && old.Title == "" {
		return nil // nothing worth going back to
	}
	return s.insertVersion(ctx, id, old, reason, now)
}

func (s *Service) insertVersion(ctx context.Context, id string, n Note, reason string, at time.Time) error {
	z, err := deflate(n.Body)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO note_versions (id, note_id, title, body, chars, reason, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.Must(uuid.NewV7()).String(), id, n.Title, z, utf8.RuneCountInString(PlainText(n.Body)), reason, at.UnixMilli()); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`DELETE FROM note_versions WHERE note_id = ? AND id NOT IN
		   (SELECT id FROM note_versions WHERE note_id = ? ORDER BY created_at DESC LIMIT ?)`, id, id, MaxVersions)
	return err
}

// Versions lists a note's kept versions, newest first.
func (s *Service) Versions(ctx context.Context, id string) ([]Version, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, title, chars, reason, created_at FROM note_versions WHERE note_id = ? ORDER BY created_at DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Version
	for rows.Next() {
		var v Version
		if err := rows.Scan(&v.ID, &v.Title, &v.Chars, &v.Reason, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetVersion reads one version, body included.
func (s *Service) GetVersion(ctx context.Context, noteID, versionID string) (Version, error) {
	var v Version
	var z []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT id, title, body, chars, reason, created_at FROM note_versions WHERE id = ? AND note_id = ?`, versionID, noteID).
		Scan(&v.ID, &v.Title, &z, &v.Chars, &v.Reason, &v.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrNotFound
	}
	if err != nil {
		return v, err
	}
	v.Body, err = inflate(z)
	return v, err
}

// RestoreVersion puts an older version back. The current state is kept as
// a version first, so restoring can itself be undone.
func (s *Service) RestoreVersion(ctx context.Context, noteID, versionID string) error {
	v, err := s.GetVersion(ctx, noteID, versionID)
	if err != nil {
		return err
	}
	cur, err := s.Get(ctx, noteID)
	if err != nil {
		return err
	}
	if cur.Title == v.Title && cur.Body == v.Body {
		return nil
	}
	if err := s.insertVersion(ctx, noteID, cur, ReasonRestore, s.now()); err != nil {
		return err
	}
	_, err = s.save(ctx, noteID, v.Title, v.Body, false)
	return err
}

// eachVersionBody streams every kept version's body (for the media sweep:
// a file an old version shows must stay).
func (s *Service) eachVersionBody(ctx context.Context, fn func(body string)) error {
	rows, err := s.db.QueryContext(ctx, `SELECT body FROM note_versions`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var z []byte
		if err := rows.Scan(&z); err != nil {
			return err
		}
		body, err := inflate(z)
		if err != nil {
			return err
		}
		fn(body)
	}
	return rows.Err()
}

// PackBody and UnpackBody convert a body to and from how versions keep it.
func PackBody(body string) ([]byte, error)     { return deflate(body) }
func UnpackBody(packed []byte) (string, error) { return inflate(packed) }

func deflate(s string) ([]byte, error) {
	var b bytes.Buffer
	w, err := flate.NewWriter(&b, flate.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(w, s); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func inflate(z []byte) (string, error) {
	r := flate.NewReader(bytes.NewReader(z))
	defer r.Close()
	b, err := io.ReadAll(r)
	return string(b), err
}
