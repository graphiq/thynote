package telemetry

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Report is a snapshot of how the app has been used and how it performed.
// It is plain data so the UI, the CLI (`thynote report`), and the agent
// can all consume it.
type Report struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`

	Notes       NoteStats    `json:"notes"`
	Tasks       TaskStats    `json:"tasks"`
	Activity    []DayCount   `json:"activity"` // notes edited per day
	Performance PerfStats    `json:"performance"`
	Search      SearchStats  `json:"search"`
	Agent       AgentStats   `json:"agent"`
	SmartTasks  SmartStats   `json:"smartTasks"`
	Contexts    []NamedCount `json:"contexts"` // where notes were written
}

// SmartStats is what smarter task extraction cost and found.
type SmartStats struct {
	Checks    int `json:"checks"` // model requests
	Cloud     int `json:"cloud"`  // of which went to a cloud model
	TokensIn  int `json:"tokensIn"`
	TokensOut int `json:"tokensOut"`
	Found     int `json:"found"`
}

type NoteStats struct {
	Total   int `json:"total"`
	Created int `json:"created"`
	Edited  int `json:"edited"`
	Words   int `json:"words"`
	Filed   int `json:"autoFiled"` // filed from schedule context
}

type TaskStats struct {
	Open    int `json:"open"`
	Done    int `json:"done"`
	Overdue int `json:"overdue"`
}

type PerfStats struct {
	Save   Latency `json:"save"`
	Search Latency `json:"search"`
	Index  Latency `json:"index"`
	Agent  Latency `json:"agent"`
}

type SearchStats struct {
	Queries      int     `json:"queries"`
	SemanticRate float64 `json:"semanticRate"` // share of searches helped by meaning
}

type AgentStats struct {
	Runs        int            `json:"runs"`
	ByStatus    map[string]int `json:"byStatus"`
	ByProvider  map[string]int `json:"byProvider"`
	CloudRuns   int            `json:"cloudRuns"`
	TokensIn    int            `json:"tokensIn"`
	TokensOut   int            `json:"tokensOut"`
	AvgSteps    float64        `json:"avgSteps"`
	Approved    int            `json:"approved"`
	Denied      int            `json:"denied"`
	ToolsCalled map[string]int `json:"toolsCalled"`
}

type Latency struct {
	Count int     `json:"count"`
	P50   float64 `json:"p50"`
	P95   float64 `json:"p95"`
	Max   float64 `json:"max"`
}

type DayCount struct {
	Day   string `json:"day"` // YYYY-MM-DD
	Count int    `json:"count"`
}

type NamedCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Reporter struct {
	db *sql.DB
}

func NewReporter(db *sql.DB) *Reporter { return &Reporter{db: db} }

// Build aggregates the last `days` days.
func (rp *Reporter) Build(ctx context.Context, days int) (Report, error) {
	if days <= 0 {
		days = 30
	}
	now := time.Now()
	var r Report
	r.To = now.UnixMilli()
	r.From = now.AddDate(0, 0, -days).UnixMilli()
	q := &querier{ctx: ctx, db: rp.db}

	q.scan(`SELECT COUNT(*) FROM notes WHERE deleted_at IS NULL`, nil, &r.Notes.Total)
	q.scan(`SELECT COUNT(*) FROM notes WHERE deleted_at IS NULL AND created_at >= ?`, []any{r.From}, &r.Notes.Created)
	q.scan(`SELECT COUNT(*) FROM notes WHERE deleted_at IS NULL AND updated_at >= ?`, []any{r.From}, &r.Notes.Edited)
	q.scan(`SELECT COUNT(*) FROM metrics WHERE name = ? AND at >= ?`, []any{ContextFiled, r.From}, &r.Notes.Filed)
	q.scan(`SELECT COALESCE(SUM(LENGTH(plain) - LENGTH(REPLACE(plain, ' ', '')) + (plain != '')), 0) FROM notes WHERE deleted_at IS NULL`, nil, &r.Notes.Words)

	q.scan(`SELECT COUNT(*) FROM tasks WHERE done = 0`, nil, &r.Tasks.Open)
	q.scan(`SELECT COUNT(*) FROM tasks WHERE done = 1`, nil, &r.Tasks.Done)
	q.scan(`SELECT COUNT(*) FROM tasks WHERE done = 0 AND due_at < ?`, []any{r.To}, &r.Tasks.Overdue)

	r.Activity = q.dayCounts(r.From)
	r.Contexts = q.named(`SELECT context, COUNT(*) FROM notes WHERE deleted_at IS NULL AND context != '' AND created_at >= ? GROUP BY context ORDER BY 2 DESC LIMIT 8`, r.From)

	r.Performance.Save = q.latency(NoteSaveMs, r.From)
	r.Performance.Search = q.latency(SearchMs, r.From)
	r.Performance.Index = q.latency(IndexMs, r.From)
	r.Performance.Agent = q.latency(AgentRunMs, r.From)

	r.Search.Queries = r.Performance.Search.Count
	var semantic int
	q.scan(`SELECT COUNT(*) FROM metrics WHERE name = ? AND value = 1 AND at >= ?`, []any{SearchSemantic, r.From}, &semantic)
	if r.Search.Queries > 0 {
		r.Search.SemanticRate = float64(semantic) / float64(r.Search.Queries)
	}

	a := &r.Agent
	a.ByStatus, a.ByProvider, a.ToolsCalled = map[string]int{}, map[string]int{}, map[string]int{}
	q.scan(`SELECT COUNT(*), COALESCE(SUM(tokens_in),0), COALESCE(SUM(tokens_out),0), COALESCE(AVG(steps),0),
	        COALESCE(SUM(locality = 'cloud'),0) FROM agent_runs WHERE started_at >= ?`,
		[]any{r.From}, &a.Runs, &a.TokensIn, &a.TokensOut, &a.AvgSteps, &a.CloudRuns)
	for _, nc := range q.named(`SELECT status, COUNT(*) FROM agent_runs WHERE started_at >= ? GROUP BY status`, r.From) {
		a.ByStatus[nc.Name] = nc.Count
	}
	for _, nc := range q.named(`SELECT provider, COUNT(*) FROM agent_runs WHERE started_at >= ? GROUP BY provider`, r.From) {
		a.ByProvider[nc.Name] = nc.Count
	}
	for _, nc := range q.named(`SELECT json_extract(e.data, '$.tool'), COUNT(*) FROM agent_events e JOIN agent_runs r ON r.id = e.run_id
	                            WHERE e.kind = 'tool_result' AND r.started_at >= ? GROUP BY 1`, r.From) {
		a.ToolsCalled[nc.Name] = nc.Count
	}
	q.scan(`SELECT COALESCE(SUM(value = 1),0), COALESCE(SUM(value = 0),0) FROM metrics WHERE name = ? AND at >= ?`,
		[]any{AgentApproval, r.From}, &a.Approved, &a.Denied)

	st := &r.SmartTasks
	q.scan(`SELECT COUNT(*), COALESCE(SUM(value),0), COALESCE(SUM(attrs LIKE '%cloud%'),0) FROM metrics WHERE name = ? AND at >= ?`,
		[]any{SmartTokensIn, r.From}, &st.Checks, &st.TokensIn, &st.Cloud)
	q.scan(`SELECT COALESCE(SUM(value),0) FROM metrics WHERE name = ? AND at >= ?`, []any{SmartTokensOut, r.From}, &st.TokensOut)
	q.scan(`SELECT COALESCE(SUM(value),0) FROM metrics WHERE name = ? AND at >= ?`, []any{SmartFound, r.From}, &st.Found)
	return r, q.err
}

// querier collects the first error so Build reads top to bottom.
type querier struct {
	ctx context.Context
	db  *sql.DB
	err error
}

func (q *querier) scan(query string, args []any, dest ...any) {
	if q.err != nil {
		return
	}
	q.err = q.db.QueryRowContext(q.ctx, query, args...).Scan(dest...)
}

func (q *querier) named(query string, args ...any) []NamedCount {
	if q.err != nil {
		return nil
	}
	rows, err := q.db.QueryContext(q.ctx, query, args...)
	if err != nil {
		q.err = err
		return nil
	}
	defer rows.Close()
	var out []NamedCount
	for rows.Next() {
		var n NamedCount
		var name sql.NullString
		if err := rows.Scan(&name, &n.Count); err != nil {
			q.err = err
			return nil
		}
		n.Name = name.String
		out = append(out, n)
	}
	return out
}

func (q *querier) dayCounts(from int64) []DayCount {
	named := q.named(`SELECT date(updated_at / 1000, 'unixepoch', 'localtime'), COUNT(*) FROM notes
	                  WHERE deleted_at IS NULL AND updated_at >= ? GROUP BY 1 ORDER BY 1`, from)
	out := make([]DayCount, len(named))
	for i, n := range named {
		out[i] = DayCount{Day: n.Name, Count: n.Count}
	}
	return out
}

func (q *querier) latency(name string, from int64) Latency {
	if q.err != nil {
		return Latency{}
	}
	rows, err := q.db.QueryContext(q.ctx, `SELECT value FROM metrics WHERE name = ? AND at >= ? ORDER BY value`, name, from)
	if err != nil {
		q.err = err
		return Latency{}
	}
	defer rows.Close()
	var vals []float64
	for rows.Next() {
		var v float64
		if err := rows.Scan(&v); err == nil {
			vals = append(vals, v)
		}
	}
	return summarize(vals)
}

func summarize(sorted []float64) Latency {
	if len(sorted) == 0 {
		return Latency{}
	}
	sort.Float64s(sorted)
	pct := func(p float64) float64 {
		i := int(math.Ceil(p*float64(len(sorted)))) - 1
		return round(sorted[max(0, i)])
	}
	return Latency{Count: len(sorted), P50: pct(0.5), P95: pct(0.95), Max: round(sorted[len(sorted)-1])}
}

func round(v float64) float64 { return math.Round(v*10) / 10 }

// Markdown renders the report for humans (export, CLI).
func (r Report) Markdown() string {
	var b strings.Builder
	from, to := time.UnixMilli(r.From).Format("2 Jan 2006"), time.UnixMilli(r.To).Format("2 Jan 2006")
	fmt.Fprintf(&b, "# thynote report\n\n%s – %s\n\n", from, to)
	fmt.Fprintf(&b, "## Notes\n\n- %d notes, %d words in total\n- %d created, %d edited in this period\n- %d auto-filed from your schedule\n\n",
		r.Notes.Total, r.Notes.Words, r.Notes.Created, r.Notes.Edited, r.Notes.Filed)
	if len(r.Contexts) > 0 {
		b.WriteString("Written during:\n\n")
		for _, c := range r.Contexts {
			fmt.Fprintf(&b, "- %s — %d\n", c.Name, c.Count)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "## Tasks\n\n- %d open (%d overdue), %d done\n\n", r.Tasks.Open, r.Tasks.Overdue, r.Tasks.Done)
	b.WriteString("## Performance (ms)\n\n| | count | p50 | p95 | max |\n|---|---|---|---|---|\n")
	for _, row := range []struct {
		name string
		l    Latency
	}{{"Save", r.Performance.Save}, {"Search", r.Performance.Search}, {"Index", r.Performance.Index}, {"Agent run", r.Performance.Agent}} {
		fmt.Fprintf(&b, "| %s | %d | %.1f | %.1f | %.1f |\n", row.name, row.l.Count, row.l.P50, row.l.P95, row.l.Max)
	}
	fmt.Fprintf(&b, "\n## Search\n\n- %d queries, %.0f%% helped by semantic matching\n\n", r.Search.Queries, r.Search.SemanticRate*100)
	a := r.Agent
	fmt.Fprintf(&b, "## Assistant\n\n- %d runs (%d on cloud models), %.1f steps on average\n- %d tokens in, %d out\n- %d actions approved, %d declined\n",
		a.Runs, a.CloudRuns, a.AvgSteps, a.TokensIn, a.TokensOut, a.Approved, a.Denied)
	for _, k := range sortedKeys(a.ByStatus) {
		fmt.Fprintf(&b, "- %s: %d\n", k, a.ByStatus[k])
	}
	if st := r.SmartTasks; st.Checks > 0 {
		fmt.Fprintf(&b, "\n## Smarter task extraction\n\n- %d checks (%d on cloud models), %d tokens in, %d out\n- %d tasks suggested\n",
			st.Checks, st.Cloud, st.TokensIn, st.TokensOut, st.Found)
	}
	return b.String()
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
