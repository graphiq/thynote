package app

import (
	"context"
	"log"
	"thynote/internal/notes"
	"time"

	"thynote/internal/media"
	"thynote/internal/telemetry"
)

// Housekeeping policy. Deleted notes stay restorable for trashDays; logs
// are kept long enough to explain any recent decision or trend.
const (
	trashDays      = notes.TrashDays
	logDays        = 180
	mediaGrace     = time.Hour        // files this fresh are never swept
	cleanupDelay   = 15 * time.Second // let startup work (indexer, Ollama) go first
	cleanupTimeout = 2 * time.Minute
)

// CleanupReport says what one pass removed.
type CleanupReport struct {
	Notes      int64
	MediaFiles int
	MediaBytes int64
	Runs       int64
	Metrics    int64
}

// cleanup runs once per launch in the background.
//
// Which media is in use is decided right at startup, before you can edit
// anything: a file is swept only if no note (deleted ones included)
// referenced it when the previous session ended. A file you remove during
// this session stays until the next launch, so undo always works. Files
// added this session are protected by mediaGrace.
func (a *App) cleanup(ctx context.Context) CleanupReport {
	ctx, cancel := context.WithTimeout(ctx, cleanupTimeout)
	defer cancel()
	var r CleanupReport
	now := time.Now()

	n, err := a.notes.PurgeDeleted(ctx, now.AddDate(0, 0, -trashDays))
	r.Notes = n
	logErr("purge trash", err)

	referenced := map[string]bool{}
	err = a.notes.EachBody(ctx, func(body string) {
		for _, f := range media.Refs(body) {
			referenced[f] = true
		}
	})
	if logErr("scan media references", err) {
		return r // without a full picture of what's used, sweep nothing
	}

	select {
	case <-ctx.Done():
		return r
	case <-time.After(cleanupDelay):
	}

	swept, err := a.media.Sweep(referenced, mediaGrace)
	r.MediaFiles, r.MediaBytes = swept.Files, swept.Bytes
	logErr("sweep media", err)

	cut := now.AddDate(0, 0, -logDays)
	r.Runs, err = a.journal.Prune(ctx, cut)
	logErr("prune decision log", err)
	r.Metrics, err = telemetry.Prune(ctx, a.db, cut)
	logErr("prune metrics", err)

	_, err = a.db.ExecContext(ctx, `PRAGMA optimize`) // cheap; keeps query plans good as tables change
	logErr("optimize", err)

	if r != (CleanupReport{}) {
		log.Printf("cleanup: %d deleted notes purged, %d unused media files (%d bytes), %d old runs, %d old metric points",
			r.Notes, r.MediaFiles, r.MediaBytes, r.Runs, r.Metrics)
	}
	return r
}

func logErr(what string, err error) bool {
	if err != nil {
		log.Printf("cleanup: %s: %v", what, err)
	}
	return err != nil
}
