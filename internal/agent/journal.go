package agent

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"thynote/internal/llm"
)

// Journal is the decision log. Every run records what was asked, exactly
// what was sent to which model, what it answered, which tools ran with
// which arguments, who approved what, and how the run ended — enough to
// explain any decision afterwards, and the substrate evals score.
type Journal struct {
	db *sql.DB
}

func NewJournal(db *sql.DB) *Journal { return &Journal{db: db} }

// Event kinds.
const (
	EvRequest          = "request"
	EvModelCall        = "model_call"
	EvApprovalAsked    = "approval_requested"
	EvApprovalDecision = "approval_resolved"
	EvToolResult       = "tool_result"
	EvLimit            = "limit"
	EvError            = "error"
	EvFinal            = "final"
)

type TraceEvent struct {
	Seq  int             `json:"seq"`
	At   int64           `json:"at"`
	Kind string          `json:"kind"`
	Data json.RawMessage `json:"data"`
}

// runLog writes one run's events. Journal failures are swallowed: losing
// a log line must never break the user's request. Events are also kept in
// memory so evals can score a run without re-reading the database.
type runLog struct {
	j      *Journal
	id     string
	seq    int
	events []TraceEvent
}

func (j *Journal) begin(ctx context.Context, p llm.Profile, model, prompt string) *runLog {
	l := &runLog{j: j, id: uuid.Must(uuid.NewV7()).String()}
	if j != nil {
		j.db.ExecContext(ctx,
			`INSERT INTO agent_runs (id, started_at, provider, model, locality, prompt) VALUES (?, ?, ?, ?, ?, ?)`,
			l.id, time.Now().UnixMilli(), p.ID, model, p.Locality, prompt)
	}
	return l
}

func (l *runLog) add(kind string, data any) {
	raw, _ := json.Marshal(data)
	l.seq++
	ev := TraceEvent{Seq: l.seq, At: time.Now().UnixMilli(), Kind: kind, Data: raw}
	l.events = append(l.events, ev)
	if l.j != nil {
		l.j.db.Exec(`INSERT INTO agent_events (run_id, seq, at, kind, data) VALUES (?, ?, ?, ?, ?)`,
			l.id, ev.Seq, ev.At, kind, string(raw))
	}
}

func (l *runLog) finish(o Outcome) {
	if l.j == nil {
		return
	}
	l.j.db.Exec(`UPDATE agent_runs SET ended_at = ?, status = ?, outcome = ?, steps = ?, tokens_in = ?, tokens_out = ? WHERE id = ?`,
		time.Now().UnixMilli(), o.Status, o.Reply, o.Steps, o.Usage.InputTokens, o.Usage.OutputTokens, l.id)
}

type RunSummary struct {
	ID        string `json:"id"`
	StartedAt int64  `json:"startedAt"`
	EndedAt   *int64 `json:"endedAt"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	Locality  string `json:"locality"`
	Prompt    string `json:"prompt"`
	Status    string `json:"status"`
	Steps     int    `json:"steps"`
	TokensIn  int    `json:"tokensIn"`
	TokensOut int    `json:"tokensOut"`
}

func (j *Journal) Runs(ctx context.Context, limit int) ([]RunSummary, error) {
	rows, err := j.db.QueryContext(ctx,
		`SELECT id, started_at, ended_at, provider, model, locality, prompt, status, steps, tokens_in, tokens_out
		 FROM agent_runs ORDER BY started_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RunSummary
	for rows.Next() {
		var r RunSummary
		if err := rows.Scan(&r.ID, &r.StartedAt, &r.EndedAt, &r.Provider, &r.Model, &r.Locality, &r.Prompt, &r.Status, &r.Steps, &r.TokensIn, &r.TokensOut); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (j *Journal) Trace(ctx context.Context, runID string) ([]TraceEvent, error) {
	rows, err := j.db.QueryContext(ctx, `SELECT seq, at, kind, data FROM agent_events WHERE run_id = ? ORDER BY seq`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TraceEvent
	for rows.Next() {
		var e TraceEvent
		var data string
		if err := rows.Scan(&e.Seq, &e.At, &e.Kind, &data); err != nil {
			return nil, err
		}
		e.Data = json.RawMessage(data)
		out = append(out, e)
	}
	return out, rows.Err()
}

// Prune drops runs that started before the cutoff, with their events.
func (j *Journal) Prune(ctx context.Context, before time.Time) (int64, error) {
	res, err := j.db.ExecContext(ctx, `DELETE FROM agent_runs WHERE started_at < ?`, before.UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
