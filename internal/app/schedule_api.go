package app

import (
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"thynote/internal/schedule"
)

type ScheduleAPI struct{ a *App }

func (s *ScheduleAPI) Blocks() ([]schedule.Block, error) { return s.a.schedule.List(s.a.ctx) }

func (s *ScheduleAPI) PutBlock(b schedule.Block) (schedule.Block, error) {
	return s.a.schedule.Put(s.a.ctx, b)
}

func (s *ScheduleAPI) DeleteBlock(id string) error { return s.a.schedule.Delete(s.a.ctx, id) }

func (s *ScheduleAPI) Active() (*schedule.Context, error) { return s.a.schedule.Active(s.a.ctx) }

// Upcoming lists calendar events for the next n days.
func (s *ScheduleAPI) Upcoming(days int) ([]schedule.Event, error) {
	now := time.Now()
	return s.a.schedule.Events(s.a.ctx, now, now.AddDate(0, 0, max(1, days)))
}

func (s *ScheduleAPI) Calendars() ([]schedule.CalendarSource, error) {
	return s.a.schedule.Sources(s.a.ctx)
}

func (s *ScheduleAPI) RemoveCalendar(name string) error {
	return s.a.schedule.RemoveSource(s.a.ctx, name)
}

func (s *ScheduleAPI) SetEventFolder(source, title, folder string) error {
	return s.a.schedule.SetEventFolder(s.a.ctx, source, title, folder)
}

// ImportCalendar asks for an .ics file (exported from Google Calendar,
// Outlook, Apple Calendar…) and imports it. A nil result means cancelled.
func (s *ScheduleAPI) ImportCalendar() (*schedule.ImportResult, error) {
	path, err := runtime.OpenFileDialog(s.a.ctx, runtime.OpenDialogOptions{
		Title:   "Import a calendar",
		Filters: []runtime.FileFilter{{DisplayName: "Calendar (*.ics)", Pattern: "*.ics;*.ical;*.ifb"}},
	})
	if err != nil || path == "" {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	res, err := s.a.schedule.ImportICS(s.a.ctx, f, filepath.Base(path))
	if err != nil {
		return nil, err
	}
	return &res, nil
}
