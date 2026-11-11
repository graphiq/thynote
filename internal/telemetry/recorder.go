// Package telemetry records local-only usage and performance metrics and
// turns them into reports. Nothing here ever makes a network call.
package telemetry

import (
	"database/sql"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"
)

// Metric names. Keep them stable: reports and evals key off them.
const (
	NoteSaveMs     = "note.save_ms"
	NoteCreated    = "note.created"
	SearchMs       = "search.ms"
	SearchSemantic = "search.semantic" // 1 when vectors contributed
	IndexMs        = "index.ms"
	IndexError     = "index.error"
	AgentRunMs     = "agent.run_ms"
	AgentSteps     = "agent.steps"
	AgentTokensIn  = "agent.tokens_in"
	AgentTokensOut = "agent.tokens_out"
	AgentApproval  = "agent.approval" // 1 granted, 0 denied
	AgentError     = "agent.error"
	ContextFiled   = "context.filed" // a note was auto-filed from the schedule

	// Smarter task extraction: one point per model request.
	SmartTokensIn  = "smarttasks.tokens_in" // attrs: locality
	SmartTokensOut = "smarttasks.tokens_out"
	SmartFound     = "smarttasks.found"
)

type point struct {
	at    int64
	name  string
	value float64
	attrs string
}

// Recorder buffers metrics and writes them in batches off the hot path,
// so measuring a save never slows the save down.
type Recorder struct {
	db      *sql.DB
	enabled atomic.Bool
	ch      chan point
	done    chan struct{}
	once    sync.Once
}

func NewRecorder(db *sql.DB, enabled bool) *Recorder {
	r := &Recorder{db: db, ch: make(chan point, 1024), done: make(chan struct{})}
	r.enabled.Store(enabled)
	go r.loop()
	return r
}

func (r *Recorder) SetEnabled(on bool) { r.enabled.Store(on) }

// Record never blocks; if the buffer is full the point is dropped.
func (r *Recorder) Record(name string, value float64, attrs map[string]string) {
	if r == nil || !r.enabled.Load() {
		return
	}
	var a string
	if len(attrs) > 0 {
		b, _ := json.Marshal(attrs)
		a = string(b)
	}
	select {
	case r.ch <- point{at: time.Now().UnixMilli(), name: name, value: value, attrs: a}:
	default:
	}
}

// Since records the milliseconds elapsed since start.
func (r *Recorder) Since(name string, start time.Time, attrs map[string]string) {
	r.Record(name, float64(time.Since(start).Microseconds())/1000, attrs)
}

func (r *Recorder) loop() {
	defer close(r.done)
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var batch []point
	flush := func() {
		if len(batch) == 0 {
			return
		}
		tx, err := r.db.Begin()
		if err == nil {
			for _, p := range batch {
				tx.Exec(`INSERT INTO metrics (at, name, value, attrs) VALUES (?, ?, ?, ?)`, p.at, p.name, p.value, p.attrs)
			}
			tx.Commit()
		}
		batch = batch[:0]
	}
	for {
		select {
		case p, ok := <-r.ch:
			if !ok {
				flush()
				return
			}
			batch = append(batch, p)
			if len(batch) >= 128 {
				flush()
			}
		case <-tick.C:
			flush()
		}
	}
}

// Close flushes pending points.
func (r *Recorder) Close() {
	r.once.Do(func() {
		close(r.ch)
		<-r.done
	})
}
