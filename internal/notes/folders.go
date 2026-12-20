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
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.dropFolder(ctx, tx, CleanPath(path)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.foldersChanged()
	return nil
}

func (s *Service) dropFolder(ctx context.Context, tx *sql.Tx, path string) error {
	parent, err := ensureFolder(ctx, tx, s.now(), parentPath(path))
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE notes SET folder_id = ?2 WHERE folder_id IN (SELECT id FROM folders WHERE `+subtree+`)`, path, parent)
	if err == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM folders WHERE `+subtree, path)
	}
	return err
}

// DeletedFolder is what DeleteFolderAndNotes removed, for undoing it.
type DeletedFolder struct {
	Folders []Folder    `json:"folders"` // itself and its subfolders
	Notes   []FiledNote `json:"notes"`
}

// FiledNote is a note and the folder it was in.
type FiledNote struct {
	ID     string `json:"id"`
	Folder string `json:"folder"`
}

// DeleteFolderAndNotes removes a folder and its subfolders, and moves every
// note in them to the trash. RestoreFolder undoes it.
func (s *Service) DeleteFolderAndNotes(ctx context.Context, path string) (DeletedFolder, error) {
	var gone DeletedFolder
	path = CleanPath(path)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return gone, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx,
		`SELECT f.name, f.color, COALESCE(n.id, '') FROM (SELECT * FROM folders WHERE `+subtree+`) f
		 LEFT JOIN notes n ON n.folder_id = f.id AND n.deleted_at IS NULL ORDER BY f.name COLLATE NOCASE`, path)
	if err != nil {
		return gone, err
	}
	defer rows.Close()
	for rows.Next() {
		var f Folder
		var id string
		if err := rows.Scan(&f.Name, &f.Color, &id); err != nil {
			return gone, err
		}
		if n := len(gone.Folders); n == 0 || gone.Folders[n-1].Name != f.Name {
			gone.Folders = append(gone.Folders, f)
		}
		if id != "" {
			gone.Folders[len(gone.Folders)-1].Count++
			gone.Notes = append(gone.Notes, FiledNote{ID: id, Folder: f.Name})
		}
	}
	if err := rows.Err(); err != nil {
		return gone, err
	}
	rows.Close()
	if len(gone.Folders) == 0 {
		return gone, errors.New("folder not found")
	}
	now := s.now().UnixMilli()
	for _, n := range gone.Notes {
		if _, err := tx.ExecContext(ctx, `UPDATE notes SET deleted_at = ? WHERE id = ?`, now, n.ID); err != nil {
			return gone, err
		}
	}
	if err := s.dropFolder(ctx, tx, path); err != nil {
		return gone, err
	}
	if err := tx.Commit(); err != nil {
		return gone, err
	}
	for _, n := range gone.Notes {
		s.emit(Change{NoteID: n.ID, Deleted: true})
	}
	s.foldersChanged()
	return gone, nil
}

// RestoreFolder puts back what DeleteFolderAndNotes removed: the folders with
// their colours, and each note where it was. Notes since deleted for good
// stay gone.
func (s *Service) RestoreFolder(ctx context.Context, gone DeletedFolder) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, f := range gone.Folders {
		id, err := ensureFolder(ctx, tx, s.now(), f.Name)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE folders SET color = ? WHERE id = ?`, f.Color, id); err != nil {
			return err
		}
	}
	for _, n := range gone.Notes {
		id, err := ensureFolder(ctx, tx, s.now(), n.Folder)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE notes SET deleted_at = NULL, folder_id = ? WHERE id = ?`, id, n.ID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, n := range gone.Notes {
		s.emit(Change{NoteID: n.ID})
	}
	s.foldersChanged()
	return nil
}

// SetFolderColor overrides a folder's automatic colour ("" goes back to automatic).
func (s *Service) SetFolderColor(ctx context.Context, path, color string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE folders SET color = ? WHERE name = ?`, color, CleanPath(path))
	return err
}
