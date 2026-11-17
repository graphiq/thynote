// Package schedule knows what the user is doing at a given moment, from
// weekly recurring blocks ("Data Structures, Mon 10:00–11:30, until Jan").
// Context is resolved deterministically: no model needed, nothing leaves
// the device.
package schedule

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Block struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Weekday    int    `json:"weekday"`  // 0 = Sunday
	StartMin   int    `json:"startMin"` // minutes since midnight
	EndMin     int    `json:"endMin"`
	Folder     string `json:"folder"` // defaults to Title when empty
	ValidFrom  *int64 `json:"validFrom"`
	ValidUntil *int64 `json:"validUntil"`
}

// Covers reports whether the block is in progress at t (local time).
func (b Block) Covers(t time.Time) bool {
	ms := t.UnixMilli()
	if b.ValidFrom != nil && ms < *b.ValidFrom {
		return false
	}
	if b.ValidUntil != nil && ms > *b.ValidUntil {
		return false
	}
	min := t.Hour()*60 + t.Minute()
	return int(t.Weekday()) == b.Weekday && min >= b.StartMin && min < b.EndMin
}

// FolderName is where notes written during this block are filed.
func (b Block) FolderName() string {
	if strings.TrimSpace(b.Folder) != "" {
		return b.Folder
	}
	return b.Title
}

func (b Block) validate() error {
	switch {
	case strings.TrimSpace(b.Title) == "":
		return errors.New("a block needs a title")
	case b.Weekday < 0 || b.Weekday > 6:
		return errors.New("weekday must be 0–6")
	case b.StartMin < 0 || b.EndMin > 24*60 || b.StartMin >= b.EndMin:
		return errors.New("a block must end after it starts")
	}
	return nil
}

func (b Block) String() string {
	return fmt.Sprintf("%s, %s %02d:%02d–%02d:%02d", b.Title, time.Weekday(b.Weekday),
		b.StartMin/60, b.StartMin%60, b.EndMin/60, b.EndMin%60)
}

type Service struct {
	db  *sql.DB
	now func() time.Time
}

func NewService(db *sql.DB) *Service { return &Service{db: db, now: time.Now} }

// SetClock replaces the service's clock, for tests that import a calendar
// with fixed dates: the import keeps only events from a day ago onward, so
// against the real clock those tests break as their dates pass.
func (s *Service) SetClock(now func() time.Time) { s.now = now }

func (s *Service) List(ctx context.Context) ([]Block, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, title, weekday, start_min, end_min, folder, valid_from, valid_until
		 FROM schedule_blocks ORDER BY weekday, start_min`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Block
	for rows.Next() {
		var b Block
		if err := rows.Scan(&b.ID, &b.Title, &b.Weekday, &b.StartMin, &b.EndMin, &b.Folder, &b.ValidFrom, &b.ValidUntil); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Put inserts or replaces a block.
func (s *Service) Put(ctx context.Context, b Block) (Block, error) {
	b.Title = strings.TrimSpace(b.Title)
	if err := b.validate(); err != nil {
		return b, err
	}
	if b.ID == "" {
		b.ID = uuid.Must(uuid.NewV7()).String()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO schedule_blocks (id, title, weekday, start_min, end_min, folder, valid_from, valid_until)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET title=excluded.title, weekday=excluded.weekday, start_min=excluded.start_min,
		   end_min=excluded.end_min, folder=excluded.folder, valid_from=excluded.valid_from, valid_until=excluded.valid_until`,
		b.ID, b.Title, b.Weekday, b.StartMin, b.EndMin, b.Folder, b.ValidFrom, b.ValidUntil)
	return b, err
}

func (s *Service) Delete(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM schedule_blocks WHERE id = ?`, id)
	return err
}

// Context is what the user is doing at a moment, from either source.
type Context struct {
	Title    string `json:"title"`
	Folder   string `json:"folder"`
	Source   string `json:"source"` // "schedule" or a calendar name
	StartsAt int64  `json:"startsAt"`
	EndsAt   int64  `json:"endsAt"`
}

// Active returns the context in progress right now, if any.
func (s *Service) Active(ctx context.Context) (*Context, error) {
	return s.ActiveAt(ctx, s.now())
}

// ActiveAt prefers a dated calendar event over a weekly block: a specific
// "Midterm review" beats the recurring "Data Structures" slot it replaces.
func (s *Service) ActiveAt(ctx context.Context, t time.Time) (*Context, error) {
	events, err := s.Events(ctx, t, t.Add(time.Millisecond))
	if err != nil {
		return nil, err
	}
	if e := latestEvent(events, t); e != nil {
		folder := e.Folder
		if folder == "" {
			folder = e.Title
		}
		return &Context{Title: e.Title, Folder: folder, Source: e.Source, StartsAt: e.StartAt, EndsAt: e.EndAt}, nil
	}
	blocks, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	b := Resolve(blocks, t)
	if b == nil {
		return nil, nil
	}
	y, m, d := t.Date()
	start := time.Date(y, m, d, 0, b.StartMin, 0, 0, t.Location())
	end := time.Date(y, m, d, 0, b.EndMin, 0, 0, t.Location())
	return &Context{Title: b.Title, Folder: b.FolderName(), Source: "schedule", StartsAt: start.UnixMilli(), EndsAt: end.UnixMilli()}, nil
}

func latestEvent(events []Event, t time.Time) *Event {
	var best *Event
	for i := range events {
		if events[i].covers(t) && (best == nil || events[i].StartAt > best.StartAt) {
			best = &events[i]
		}
	}
	return best
}

// Resolve picks the block covering t. When blocks overlap, the one that
// started most recently wins: it is the more specific context.
func Resolve(blocks []Block, t time.Time) *Block {
	var best *Block
	for i := range blocks {
		if !blocks[i].Covers(t) {
			continue
		}
		if best == nil || blocks[i].StartMin > best.StartMin {
			best = &blocks[i]
		}
	}
	return best
}
