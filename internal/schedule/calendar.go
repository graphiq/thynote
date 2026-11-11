package schedule

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Event is one dated occurrence imported from a calendar.
type Event struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Title   string `json:"title"`
	StartAt int64  `json:"startAt"`
	EndAt   int64  `json:"endAt"`
	Folder  string `json:"folder"`
}

func (e Event) covers(t time.Time) bool {
	ms := t.UnixMilli()
	return ms >= e.StartAt && ms < e.EndAt
}

type ImportResult struct {
	Source      string `json:"source"`
	Occurrences int    `json:"occurrences"` // dated rows created
	Events      int    `json:"events"`      // distinct calendar events
	SkippedAll  int    `json:"skippedAllDay"`
}

type CalendarSource struct {
	Name   string `json:"name"`
	Events int    `json:"events"`
}

// ImportHorizon is how far ahead recurring events are expanded. Re-import
// (or a future subscription refresh) extends it.
const ImportHorizon = 180 * 24 * time.Hour

// ImportICS replaces everything previously imported from the same
// calendar. All-day events are skipped: "Exam week" spanning a day says
// little about which note you're writing right now.
func (s *Service) ImportICS(ctx context.Context, r io.Reader, fallbackName string) (ImportResult, error) {
	cal, err := parseICS(r)
	if err != nil {
		return ImportResult{}, err
	}
	source := strings.TrimSpace(cal.Name)
	if source == "" {
		source = strings.TrimSuffix(fallbackName, ".ics")
	}
	if len(cal.Events) == 0 {
		return ImportResult{}, fmt.Errorf("no events found in %s", fallbackName)
	}

	now := s.now()
	from, to := now.Add(-24*time.Hour), now.Add(ImportHorizon)

	// Overrides (RECURRENCE-ID) replace one occurrence of their series.
	overridden := map[string][]time.Time{}
	for _, ev := range cal.Events {
		if ev.RecurID != nil {
			overridden[ev.UID] = append(overridden[ev.UID], *ev.RecurID)
		}
	}

	res := ImportResult{Source: source}
	var rows []Event
	for _, ev := range cal.Events {
		if ev.AllDay {
			res.SkippedAll++
			continue
		}
		if ev.Cancelled || strings.TrimSpace(ev.Summary) == "" {
			continue
		}
		if ev.RecurID == nil {
			ev.ExDates = append(ev.ExDates, overridden[ev.UID]...)
		} else {
			ev.RRule = "" // an override is a single occurrence
		}
		occ := expand(ev, from, to)
		if len(occ) > 0 {
			res.Events++
		}
		for _, o := range occ {
			rows = append(rows, Event{
				ID: uuid.Must(uuid.NewV7()).String(), Source: source, Title: strings.TrimSpace(ev.Summary),
				StartAt: o.Start.UnixMilli(), EndAt: o.End.UnixMilli(),
			})
		}
	}
	res.Occurrences = len(rows)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_events WHERE source = ?`, source); err != nil {
		return res, err
	}
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO calendar_events (id, source, uid, title, start_at, end_at, folder) VALUES (?, ?, ?, ?, ?, ?, '')`)
	if err != nil {
		return res, err
	}
	defer stmt.Close()
	for _, e := range rows {
		if _, err := stmt.ExecContext(ctx, e.ID, e.Source, e.ID, e.Title, e.StartAt, e.EndAt); err != nil {
			return res, err
		}
	}
	return res, tx.Commit()
}

// Events lists imported occurrences overlapping [from, to).
func (s *Service) Events(ctx context.Context, from, to time.Time) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, source, title, start_at, end_at, folder FROM calendar_events
		 WHERE start_at < ? AND end_at > ? ORDER BY start_at`, to.UnixMilli(), from.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Source, &e.Title, &e.StartAt, &e.EndAt, &e.Folder); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Service) Sources(ctx context.Context) ([]CalendarSource, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT source, COUNT(*) FROM calendar_events GROUP BY source ORDER BY source`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CalendarSource
	for rows.Next() {
		var c CalendarSource
		if err := rows.Scan(&c.Name, &c.Events); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) RemoveSource(ctx context.Context, name string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM calendar_events WHERE source = ?`, name)
	return err
}

// SetEventFolder files every occurrence of a calendar event title under a
// folder, so "CS201 Lecture" can map to "Data Structures".
func (s *Service) SetEventFolder(ctx context.Context, source, title, folder string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE calendar_events SET folder = ? WHERE source = ? AND title = ?`, strings.TrimSpace(folder), source, title)
	return err
}

// RenameFolder keeps filing pointed at a renamed or moved folder, including
// its subfolders. Blocks and events with no explicit folder file under their
// title, so those are pinned to the new name too.
func (s *Service) RenameFolder(ctx context.Context, from, to string) error {
	for _, table := range []string{"schedule_blocks", "calendar_events"} {
		_, err := s.db.ExecContext(ctx, `UPDATE `+table+` SET folder = ?2 WHERE folder = '' AND title = ?1 COLLATE NOCASE`, from, to)
		if err == nil {
			_, err = s.db.ExecContext(ctx, `UPDATE `+table+` SET folder = ?2 || substr(folder, length(?1) + 1)
				WHERE folder = ?1 COLLATE NOCASE OR substr(folder, 1, length(?1) + 1) = ?1 || '/' COLLATE NOCASE`, from, to)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
