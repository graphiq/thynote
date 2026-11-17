package notes

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Folders nest by path: "School/Data Structures" lives inside "School".
// The full path is the folder's identity everywhere (schedule filing, the
// agent's tools, the UI), so nesting needs no extra schema.

// CleanPath trims each segment and drops empty ones: " a / /b " → "a/b".
func CleanPath(p string) string {
	var parts []string
	for _, seg := range strings.Split(p, "/") {
		if seg = strings.TrimSpace(seg); seg != "" {
			parts = append(parts, seg)
		}
	}
	return strings.Join(parts, "/")
}

// parentPath is "" for a top-level folder.
func parentPath(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i]
	}
	return ""
}

type execQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// ensureFolder returns the id for a path, creating it and any missing
// ancestors. An empty path means unfiled (nil).
func ensureFolder(ctx context.Context, q execQuerier, now time.Time, path string) (any, error) {
	path = CleanPath(path)
	if path == "" {
		return nil, nil
	}
	segs := strings.Split(path, "/")
	var id string
	for i := range segs {
		prefix := strings.Join(segs[:i+1], "/")
		err := q.QueryRowContext(ctx, `SELECT id FROM folders WHERE name = ?`, prefix).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			id = uuid.Must(uuid.NewV7()).String()
			_, err = q.ExecContext(ctx, `INSERT INTO folders (id, name, created_at) VALUES (?, ?, ?)`, id, prefix, now.UnixMilli())
		}
		if err != nil {
			return nil, err
		}
	}
	return id, nil
}

// FirstMissingFolder returns the top-most folder along a path that doesn't
// exist yet ("School" for "School/Physics" in an empty database), or "".
func (s *Service) FirstMissingFolder(ctx context.Context, path string) string {
	segs := strings.Split(CleanPath(path), "/")
	for i := range segs {
		prefix := strings.Join(segs[:i+1], "/")
		if prefix == "" {
			return ""
		}
		var id string
		if s.db.QueryRowContext(ctx, `SELECT id FROM folders WHERE name = ?`, prefix).Scan(&id) != nil {
			return prefix
		}
	}
	return ""
}

// Folders lists every folder path with the number of notes directly in it.
func (s *Service) Folders(ctx context.Context) ([]Folder, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT f.name, COUNT(n.id), f.color FROM folders f
		 LEFT JOIN notes n ON n.folder_id = f.id AND n.deleted_at IS NULL
		 GROUP BY f.id ORDER BY f.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Folder
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.Name, &f.Count, &f.Color); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Service) CreateFolder(ctx context.Context, path string) error {
	if CleanPath(path) == "" {
		return errors.New("folder name can't be empty")
	}
	_, err := ensureFolder(ctx, s.db, s.now(), path)
	if err == nil {
		s.foldersChanged()
	}
	return err
}

// subtree selects a folder and everything inside it.
const subtree = `name = ?1 COLLATE NOCASE OR substr(name, 1, length(?1) + 1) = ?1 || '/' COLLATE NOCASE`

// RenameFolder renames or moves a folder with everything inside it.
// "School/DS" → "School/Data Structures" renames; → "Archive/DS" moves.
// Landing on an existing folder merges into it.
func (s *Service) RenameFolder(ctx context.Context, from, to string) error {
	from, to = CleanPath(from), CleanPath(to)
	if from == "" || to == "" {
		return errors.New("folder name can't be empty")
	}
	if from == to {
		return nil
	}
	if strings.HasPrefix(strings.ToLower(to)+"/", strings.ToLower(from)+"/") && !strings.EqualFold(from, to) {
		return errors.New("a folder can't go inside itself")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	type row struct{ id, name string }
	var moving []row
	rs, err := tx.QueryContext(ctx, `SELECT id, name FROM folders WHERE `+subtree+` ORDER BY length(name)`, from)
	if err != nil {
		return err
	}
	for rs.Next() {
		var r row
		if err := rs.Scan(&r.id, &r.name); err != nil {
			rs.Close()
			return err
		}
		moving = append(moving, r)
	}
	rs.Close()
	if len(moving) == 0 {
		return errors.New("folder not found")
	}

	if _, err := ensureFolder(ctx, tx, s.now(), parentPath(to)); err != nil {
		return err
	}
	for _, r := range moving { // parents first, so children land under the new path
		name := to + r.name[len(from):]
		var existing string
		err := tx.QueryRowContext(ctx, `SELECT id FROM folders WHERE name = ?`, name).Scan(&existing)
		switch {
		case errors.Is(err, sql.ErrNoRows) || existing == r.id:
			_, err = tx.ExecContext(ctx, `UPDATE folders SET name = ? WHERE id = ?`, name, r.id)
		case err == nil:
			if _, err = tx.ExecContext(ctx, `UPDATE notes SET folder_id = ? WHERE folder_id = ?`, existing, r.id); err == nil {
				_, err = tx.ExecContext(ctx, `DELETE FROM folders WHERE id = ?`, r.id)
			}
		}
		if err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.foldersChanged()
	return nil
}

// DeleteFolder removes a folder and its subfolders. Notes are never
// deleted with it: they move up to the parent folder (or become unfiled).
func (s *Service) DeleteFolder(ctx context.Context, path string) error {
	path = CleanPath(path)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	parent, err := ensureFolder(ctx, tx, s.now(), parentPath(path))
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE notes SET folder_id = ?2 WHERE folder_id IN (SELECT id FROM folders WHERE `+subtree+`)`, path, parent)
	if err == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM folders WHERE `+subtree, path)
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.foldersChanged()
	return nil
}

// SetFolderColor overrides a folder's automatic colour ("" goes back to automatic).
func (s *Service) SetFolderColor(ctx context.Context, path, color string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE folders SET color = ? WHERE name = ?`, color, CleanPath(path))
	return err
}
