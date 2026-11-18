package app

import (
	"context"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"thynote/internal/syncer"
)

// SyncAPI keeps this user's own computers in step (internal/syncer).
type SyncAPI struct{ a *App }

func (s *SyncAPI) Status() syncer.Status { return s.a.sync.Status(s.a.ctx) }

// StartPairing shows a code to type on the other computer.
func (s *SyncAPI) StartPairing() (syncer.PairInfo, error) { return s.a.sync.StartPairing() }

func (s *SyncAPI) CancelPairing() { s.a.sync.CancelPairing() }

// Join pairs with the computer showing this code and reports its name.
// address is only needed on networks where computers can't find each other.
func (s *SyncAPI) Join(code, address string) (string, error) {
	ctx, cancel := context.WithTimeout(s.a.ctx, 40*time.Second)
	defer cancel()
	return s.a.sync.Join(ctx, code, address)
}

func (s *SyncAPI) RemovePeer(id string) error { return s.a.sync.RemovePeer(s.a.ctx, id) }

func (s *SyncAPI) SyncNow() { s.a.sync.SyncNow() }

// ChooseDrive starts syncing through a USB drive or folder the user picks.
// It reports the folder, or "" if cancelled.
func (s *SyncAPI) ChooseDrive() (string, error) {
	dir, err := runtime.OpenDirectoryDialog(s.a.ctx, runtime.OpenDialogOptions{Title: "Choose a USB drive or folder"})
	if err != nil || dir == "" {
		return "", err
	}
	return dir, s.a.sync.UseDrive(s.a.ctx, dir)
}

func (s *SyncAPI) ForgetDrive() error { return s.a.sync.ForgetDrive(s.a.ctx) }
