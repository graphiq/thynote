package notes

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Writes that arrive from another of the user's computers (internal/syncer).
// They keep the other computer's timestamps, and whatever they replace stays
// in version history.

// SyncedContent is a note's title and text, as another computer has them.
type SyncedContent struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

// SyncedMeta is where a note lives. It syncs apart from the text, so moving
// a note on one computer and editing it on another both survive.
type SyncedMeta struct {
	ID        string `json:"id"`
	Folder    string `json:"folder"`
	Icon      string `json:"icon"`
	Context   string `json:"context"`
	DeletedAt *int64 `json:"deletedAt,omitempty"`
}

// ApplySyncedContent writes a note's text from another computer. conflict
// says both computers edited it: what's here is always kept as a version
// then, and otherwise once per stretch of incoming edits.
func (s *Service) ApplySyncedContent(ctx context.Context, c SyncedContent, conflict bool) error {
	var cur Note
	var deleted sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT title, body, deleted_at FROM notes WHERE id = ?`, c.ID).Scan(&cur.Title, &cur.Body, &deleted)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO notes (id, title, body, plain, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			c.ID, c.Title, c.Body, PlainText(c.Body), c.CreatedAt, c.UpdatedAt)
		if err == nil {
			s.emit(Change{NoteID: c.ID, Synced: true})
		}
		return err
	}
	if err != nil {
		return err
	}
	if cur.Title != c.Title || cur.Body != c.Body {
		if err := s.keepSynced(ctx, c.ID, cur, conflict); err != nil {
			return err
		}
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE notes SET title = ?, body = ?, plain = ?, created_at = ?, updated_at = ? WHERE id = ?`,
		c.Title, c.Body, PlainText(c.Body), c.CreatedAt, c.UpdatedAt, c.ID); err != nil {
		return err
	}
	// The editor may still hold the old text; its next save must not erase
	// what just arrived without a trace (keepVersion).
	s.justSynced.Store(c.ID, true)
	s.emit(Change{NoteID: c.ID, Deleted: deleted.Valid, Synced: true})
	return nil
}

// keepSynced keeps the note as it is here before incoming text replaces it.
func (s *Service) keepSynced(ctx context.Context, id string, cur Note, conflict bool) error {
	if PlainText(cur.Body) == "" && cur.Title == "" {
		return nil
	}
	now := s.now()
	if conflict {
		return s.insertVersion(ctx, id, cur, ReasonConflict, now)
	}
	var lastAt int64
	var reason string
	err := s.db.QueryRowContext(ctx,
		`SELECT created_at, reason FROM note_versions WHERE note_id = ? ORDER BY created_at DESC LIMIT 1`, id).Scan(&lastAt, &reason)
	if err == nil && reason == ReasonSync && now.Sub(time.UnixMilli(lastAt)) < VersionGap {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return s.insertVersion(ctx, id, cur, ReasonSync, now)
}

// ApplySyncedMeta files a note as another computer has it. ErrNotFound means
// its text hasn't arrived yet.
func (s *Service) ApplySyncedMeta(ctx context.Context, m SyncedMeta) error {
	folderID, err := ensureFolder(ctx, s.db, s.now(), m.Folder)
	if err != nil {
		return err
	}
	var deleted any
	if m.DeletedAt != nil {
		deleted = *m.DeletedAt
	}
	res, err := s.db.ExecContext(ctx, `UPDATE notes SET folder_id = ?, icon = ?, context = ?, deleted_at = ? WHERE id = ?`,
		folderID, m.Icon, m.Context, deleted, m.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.foldersChanged()
	s.emit(Change{NoteID: m.ID, Deleted: m.DeletedAt != nil, Synced: true})
	return nil
}

// PurgeSynced removes a note that was deleted for good on another computer.
func (s *Service) PurgeSynced(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM notes WHERE id = ?`, id); err != nil {
		return err
	}
	s.emit(Change{NoteID: id, Deleted: true, Synced: true})
	return nil
}

// ApplySyncedFolder creates a folder, or brings its name and colour in line.
func (s *Service) ApplySyncedFolder(ctx context.Context, name, color string) error {
	name = CleanPath(name)
	if name == "" {
		return nil
	}
	if _, err := ensureFolder(ctx, s.db, s.now(), name); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE folders SET name = ?, color = ? WHERE name = ?`, name, color, name); err != nil {
		return err
	}
	s.foldersChanged()
	return nil
}

// DeleteSyncedFolder removes a folder another computer deleted, unless
// something here still lives in it: nothing is ever lost to a folder delete.
func (s *Service) DeleteSyncedFolder(ctx context.Context, name string) error {
	name = CleanPath(name)
	var used int
	err := s.db.QueryRowContext(ctx,
		`SELECT (SELECT COUNT(*) FROM notes n JOIN folders f ON f.id = n.folder_id WHERE f.name = ?1)
		      + (SELECT COUNT(*) FROM folders WHERE lower(name) LIKE lower(?2) ESCAPE '\')`,
		name, likePrefix(name)+"/%").Scan(&used)
	if err != nil || used > 0 {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM folders WHERE name = ?`, name); err != nil {
		return err
	}
	s.foldersChanged()
	return nil
}

func likePrefix(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
