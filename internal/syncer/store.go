package syncer

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"time"

	"thynote/internal/media"
	"thynote/internal/notes"
)

// store reads this computer's data as records and writes other computers'
// records back. Changes are found by comparing what's in the tables with what
// was last recorded, so nothing else in the app has to know sync exists.
//
// The database has a single connection: rows are always read to the end
// before the next query.
type store struct {
	db      *sql.DB
	notes   *notes.Service
	media   *media.Store
	replica string
	now     func() time.Time
	self    string // this computer's device id

	changedNotes                  []string // what the last apply touched
	changedTasks, changedSchedule bool
	removed                       bool // another computer removed this one
}

var errWaiting = errors.New("waiting for what it depends on")

func newStore(ctx context.Context, db *sql.DB, ns *notes.Service, m *media.Store) (*store, error) {
	st := &store{db: db, notes: ns, media: m, now: time.Now}
	r, err := st.state(ctx, "replica")
	if err != nil {
		return nil, err
	}
	if r == "" {
		if r, err = st.freshReplica(ctx); err != nil {
			return nil, err
		}
	}
	st.replica = r
	return st, nil
}

func (st *store) state(ctx context.Context, key string) (string, error) {
	var v string
	err := st.db.QueryRowContext(ctx, `SELECT value FROM sync_state WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (st *store) setState(ctx context.Context, key, value string) error {
	_, err := st.db.ExecContext(ctx,
		`INSERT INTO sync_state (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// freshReplica starts a new edit counter. A database restored from a backup
// has gone back in time: reusing its old counter would make new edits look
// like ones other computers have already seen.
func (st *store) freshReplica(ctx context.Context) (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	r := hex.EncodeToString(b)
	st.replica = r
	return r, st.setState(ctx, "replica", r)
}

func (st *store) records(ctx context.Context) (map[string]*Record, error) {
	rows, err := st.db.QueryContext(ctx, `SELECT key, vv, mtime, origin, hash, deleted, lost, seen, pending FROM sync_records`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*Record{}
	for rows.Next() {
		var r Record
		var vv, lost string
		var pending sql.NullString
		if err := rows.Scan(&r.Key, &vv, &r.MTime, &r.Origin, &r.Hash, &r.Deleted, &lost, &r.seen, &pending); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(vv), &r.VV); err != nil {
			return nil, err
		}
		if lost != "" {
			r.Lost = strings.Split(lost, ",")
		}
		if pending.Valid {
			r.pending = []byte(pending.String)
		}
		out[r.Key] = &r
	}
	return out, rows.Err()
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func putRecord(ctx context.Context, q execer, r Record) error {
	vv, err := json.Marshal(r.VV)
	if err != nil {
		return err
	}
	var pending any
	if r.pending != nil {
		pending = string(r.pending)
	}
	_, err = q.ExecContext(ctx,
		`INSERT INTO sync_records (key, vv, mtime, origin, hash, deleted, lost, seen, pending) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET vv = excluded.vv, mtime = excluded.mtime, origin = excluded.origin, hash = excluded.hash,
		   deleted = excluded.deleted, lost = excluded.lost, seen = excluded.seen, pending = excluded.pending`,
		r.Key, string(vv), r.MTime, r.Origin, r.Hash, r.Deleted, strings.Join(r.Lost, ","), r.seen, pending)
	return err
}

// ---------- reading this computer's data ----------

type item struct {
	key   string
	hash  string
	mtime int64 // when it was edited; 0 = now
	seen  int64
}

type peerData struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Sign    string `json:"sign"`
	Box     string `json:"box"`
	Revoked bool   `json:"revoked,omitempty"`
}

type folderData struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type taskData struct {
	ID          string  `json:"id"`
	NoteID      string  `json:"noteId,omitempty"`
	Fingerprint string  `json:"fingerprint"`
	Text        string  `json:"text"`
	DueAt       *int64  `json:"dueAt,omitempty"`
	HasTime     bool    `json:"hasTime,omitempty"`
	Done        bool    `json:"done,omitempty"`
	Source      string  `json:"source"`
	SourceLine  *string `json:"sourceLine,omitempty"`
	CreatedAt   int64   `json:"createdAt"`
}

type doneData struct {
	NoteID      string `json:"noteId"`
	Fingerprint string `json:"fingerprint"`
	Done        bool   `json:"done"`
}

type blockData struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Weekday    int    `json:"weekday"`
	StartMin   int    `json:"startMin"`
	EndMin     int    `json:"endMin"`
	Folder     string `json:"folder"`
	ValidFrom  *int64 `json:"validFrom,omitempty"`
	ValidUntil *int64 `json:"validUntil,omitempty"`
}

type eventData struct {
	ID      string `json:"id"`
	UID     string `json:"uid"`
	Title   string `json:"title"`
	StartAt int64  `json:"startAt"`
	EndAt   int64  `json:"endAt"`
	Folder  string `json:"folder"`
}

type calendarData struct {
	Source string      `json:"source"`
	Events []eventData `json:"events"`
}

func taskKey(t taskData) string {
	if t.NoteID != "" && (t.Source == "suggested" || t.Source == "dismissed") {
		return kindTask + "n:" + t.NoteID + ":" + t.Fingerprint
	}
	return kindTask + "i:" + t.ID
}

// collect lists everything synced as it stands now.
func (st *store) collect(ctx context.Context, recs map[string]*Record) ([]item, error) {
	var out []item

	// Note text: hashed only when it changed since last time.
	type stamp struct {
		id      string
		updated int64
	}
	var stale []stamp
	rows, err := st.db.QueryContext(ctx, `SELECT n.id, n.updated_at FROM notes n WHERE `+notLocked)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var s stamp
		if err := rows.Scan(&s.id, &s.updated); err != nil {
			rows.Close()
			return nil, err
		}
		key := kindNote + s.id
		if r := recs[key]; r != nil && !r.Deleted && r.seen == s.updated && r.Hash != "" {
			out = append(out, item{key: key, hash: r.Hash, mtime: s.updated, seen: s.updated})
			continue
		}
		stale = append(stale, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, s := range stale {
		b, err := st.payload(ctx, kindNote+s.id)
		if err != nil {
			return nil, err
		}
		if b != nil {
			out = append(out, item{key: kindNote + s.id, hash: hashOf(b), mtime: s.updated, seen: s.updated})
		}
	}

	others, err := st.others(ctx, recs)
	if err != nil {
		return nil, err
	}
	for key, b := range others {
		out = append(out, item{key: key, hash: hashOf(b)})
	}
	return out, nil
}

// others is the content of every record except note text, in one pass.
func (st *store) others(ctx context.Context, recs map[string]*Record) (map[string][]byte, error) {
	out := map[string][]byte{}
	add := func(key string, v any) error {
		b, err := json.Marshal(v)
		if err == nil {
			out[key] = b
		}
		return err
	}
	metas, err := st.allMeta(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range metas {
		if err := add(kindMeta+m.ID, m); err != nil {
			return nil, err
		}
	}
	folders, err := st.allFolders(ctx)
	if err != nil {
		return nil, err
	}
	for _, f := range folders {
		if err := add(kindFolder+strings.ToLower(f.Name), f); err != nil {
			return nil, err
		}
	}
	peers, err := st.allPeers(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range peers {
		if err := add(kindPeer+p.ID, p); err != nil {
			return nil, err
		}
	}
	tasks, dones, err := st.allTasks(ctx, recs)
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		if err := add(taskKey(t), t); err != nil {
			return nil, err
		}
	}
	for _, d := range dones {
		if err := add(kindDone+d.NoteID+":"+d.Fingerprint, d); err != nil {
			return nil, err
		}
	}
	blocks, err := st.allBlocks(ctx)
	if err != nil {
		return nil, err
	}
	for _, b := range blocks {
		if err := add(kindBlock+b.ID, b); err != nil {
			return nil, err
		}
	}
	cals, err := st.allCalendars(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range cals {
		if err := add(kindCal+c.Source, c); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (st *store) allMeta(ctx context.Context) ([]notes.SyncedMeta, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT n.id, COALESCE(f.name, ''), n.icon, n.context, n.deleted_at FROM notes n LEFT JOIN folders f ON f.id = n.folder_id WHERE `+notLocked)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notes.SyncedMeta
	for rows.Next() {
		var m notes.SyncedMeta
		var del sql.NullInt64
		if err := rows.Scan(&m.ID, &m.Folder, &m.Icon, &m.Context, &del); err != nil {
			return nil, err
		}
		m.Folder = strings.ToLower(m.Folder) // folder names ignore case; their spelling syncs with the folder
		if del.Valid {
			m.DeletedAt = &del.Int64
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (st *store) allFolders(ctx context.Context) ([]folderData, error) {
	rows, err := st.db.QueryContext(ctx, `SELECT name, color FROM folders`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []folderData
	for rows.Next() {
		var f folderData
		if err := rows.Scan(&f.Name, &f.Color); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (st *store) allPeers(ctx context.Context) ([]peerData, error) {
	rows, err := st.db.QueryContext(ctx, `SELECT id, name, sign_key, box_key, revoked FROM sync_peers`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []peerData
	for rows.Next() {
		var p peerData
		if err := rows.Scan(&p.ID, &p.Name, &p.Sign, &p.Box, &p.Revoked); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// allTasks splits tasks into those synced whole (added by hand or suggested)
// and those found in a note's text, where only "ticked off" is the user's.
func (st *store) allTasks(ctx context.Context, recs map[string]*Record) ([]taskData, []doneData, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT id, COALESCE(note_id, ''), fingerprint, text, due_at, has_time, done, source, source_line, created_at FROM tasks`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var whole []taskData
	var dones []doneData
	for rows.Next() {
		var t taskData
		var due sql.NullInt64
		var line sql.NullString
		if err := rows.Scan(&t.ID, &t.NoteID, &t.Fingerprint, &t.Text, &due, &t.HasTime, &t.Done, &t.Source, &line, &t.CreatedAt); err != nil {
			return nil, nil, err
		}
		if t.Source == "extracted" {
			key := kindDone + t.NoteID + ":" + t.Fingerprint
			if t.Done || recs[key] != nil {
				dones = append(dones, doneData{NoteID: t.NoteID, Fingerprint: t.Fingerprint, Done: t.Done})
			}
			continue
		}
		if due.Valid {
			t.DueAt = &due.Int64
		}
		if line.Valid {
			t.SourceLine = &line.String
		}
		whole = append(whole, t)
	}
	return whole, dones, rows.Err()
}

func (st *store) allBlocks(ctx context.Context) ([]blockData, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT id, title, weekday, start_min, end_min, folder, valid_from, valid_until FROM schedule_blocks`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []blockData
	for rows.Next() {
		var b blockData
		var from, until sql.NullInt64
		if err := rows.Scan(&b.ID, &b.Title, &b.Weekday, &b.StartMin, &b.EndMin, &b.Folder, &from, &until); err != nil {
			return nil, err
		}
		if from.Valid {
			b.ValidFrom = &from.Int64
		}
		if until.Valid {
			b.ValidUntil = &until.Int64
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// allCalendars keeps one imported calendar as one record: importing it again
// replaces its events all at once.
func (st *store) allCalendars(ctx context.Context) ([]calendarData, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT source, id, uid, title, start_at, end_at, folder FROM calendar_events ORDER BY source, uid, start_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []calendarData
	for rows.Next() {
		var src string
		var e eventData
		if err := rows.Scan(&src, &e.ID, &e.UID, &e.Title, &e.StartAt, &e.EndAt, &e.Folder); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].Source != src {
			out = append(out, calendarData{Source: src})
		}
		out[len(out)-1].Events = append(out[len(out)-1].Events, e)
	}
	return out, rows.Err()
}

// payload is a record's content as it stands now; nil if it's gone.
func (st *store) payload(ctx context.Context, key string) ([]byte, error) {
	if strings.HasPrefix(key, kindNote) {
		var c notes.SyncedContent
		err := st.db.QueryRowContext(ctx, `SELECT n.id, n.title, n.body, n.created_at, n.updated_at FROM notes n WHERE n.id = ? AND `+notLocked, key[len(kindNote):]).
			Scan(&c.ID, &c.Title, &c.Body, &c.CreatedAt, &c.UpdatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return json.Marshal(c)
	}
	all, err := st.others(ctx, map[string]*Record{key: {}})
	if err != nil {
		return nil, err
	}
	return all[key], nil
}

// scan records every change made here since the last scan.
func (st *store) scan(ctx context.Context) error {
	st.retryPending(ctx)
	before, err := lockedNotes(ctx, st.db)
	if err != nil {
		return err
	}
	recs, err := st.records(ctx)
	if err != nil {
		return err
	}
	items, err := st.collect(ctx, recs)
	if err != nil {
		return err
	}
	now := st.now().UnixMilli()
	tx, err := st.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// A note locked since the scan began is missing from items, not gone.
	after, err := lockedNotes(ctx, tx)
	if err != nil {
		return err
	}
	locked := func(key string) bool { id := noteOf(key); return before[id] || after[id] }
	present := make(map[string]bool, len(items))
	for _, it := range items {
		present[it.key] = true
		if locked(it.key) {
			continue
		}
		r := recs[it.key]
		if r != nil && r.pending != nil {
			continue
		}
		if r != nil && !r.Deleted && r.Hash == it.hash {
			if r.seen != it.seen {
				r.seen = it.seen
				if err := putRecord(ctx, tx, *r); err != nil {
					return err
				}
			}
			continue
		}
		next := Record{Key: it.key, VV: VV{}, MTime: it.mtime, Origin: st.replica, Hash: it.hash, seen: it.seen}
		if next.MTime == 0 {
			next.MTime = now
		}
		if r != nil {
			next.VV, next.Lost = r.VV.merged(nil), r.Lost
		}
		next.VV[st.replica]++
		if err := putRecord(ctx, tx, next); err != nil {
			return err
		}
	}
	for key, r := range recs {
		if present[key] || r.Deleted || r.pending != nil || !canVanish(key) || locked(key) {
			continue
		}
		next := Record{Key: key, VV: r.VV.merged(nil), MTime: now, Origin: st.replica, Deleted: true, Lost: r.Lost}
		next.VV[st.replica]++
		if err := putRecord(ctx, tx, next); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Locked notes (internal/vault) don't sync. Here their rows are empty, and
// that must reach no other computer as an edit or a deletion; nor may anything
// that arrives for one be written here in the clear. Their records rest as they
// are, and once the lock is removed the note syncs again as one just edited.
const notLocked = `NOT EXISTS (SELECT 1 FROM locked_notes l WHERE l.note_id = n.id)`

func lockedNotes(ctx context.Context, q interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT note_id FROM locked_notes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// noteOf is the note a record is about; "" for other kinds.
func noteOf(key string) string {
	for _, kind := range []string{kindNote, kindMeta, kindDone, kindTask + "n:"} {
		if rest, ok := strings.CutPrefix(key, kind); ok {
			id, _, _ := strings.Cut(rest, ":")
			return id
		}
	}
	return ""
}

// canVanish: a missing row means it was deleted here. Not for "ticked off"
// states (the note's text decides whether that task exists) or computers
// (they're revoked, never forgotten).
func canVanish(key string) bool {
	return !strings.HasPrefix(key, kindDone) && !strings.HasPrefix(key, kindPeer)
}

// digest fingerprints all records: equal digests mean nothing to exchange.
func digest(recs map[string]*Record) string {
	keys := make([]string, 0, len(recs))
	for k := range recs {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	for _, k := range keys {
		vv, _ := json.Marshal(recs[k].VV)
		b.WriteString(k)
		b.Write(vv)
		b.WriteString(recs[k].Hash)
	}
	return hashOf([]byte(b.String()))
}

// ---------- applying what other computers have ----------

// merge applies a batch of remote records and reports how many changed
// something here.
func (st *store) merge(ctx context.Context, batch []Record) (int, error) {
	sortForApply(batch)
	locked, err := lockedNotes(ctx, st.db)
	if err != nil {
		return 0, err
	}
	applied := 0
	for _, remote := range batch {
		if locked[noteOf(remote.Key)] {
			continue
		}
		recs, err := st.recordOf(ctx, remote.Key)
		if err != nil {
			return applied, err
		}
		v, next, conflict := decide(recs, remote)
		switch v {
		case ignore:
			continue
		case mergeOnly:
			if err := putRecord(ctx, st.db, next); err != nil {
				return applied, err
			}
			continue
		}
		// Edited here since the last scan: leave it for the next round,
		// where it's compared properly instead of being overwritten.
		if recs != nil && recs.pending == nil {
			cur, err := st.payload(ctx, remote.Key)
			if err != nil {
				return applied, err
			}
			appeared := recs.Deleted && cur != nil
			vanished := !recs.Deleted && cur == nil && canVanish(remote.Key)
			edited := !recs.Deleted && cur != nil && hashOf(cur) != recs.Hash
			if appeared || vanished || edited {
				continue
			}
		}
		next.Data = nil
		err = st.apply(ctx, remote, conflict)
		switch {
		case errors.Is(err, errWaiting):
			next.pending = remote.Data
		case err != nil:
			return applied, err
		default:
			applied++
		}
		if strings.HasPrefix(next.Key, kindNote) && !next.Deleted {
			var c notes.SyncedContent
			if json.Unmarshal(remote.Data, &c) == nil {
				next.seen = c.UpdatedAt
			}
		}
		if err := putRecord(ctx, st.db, next); err != nil {
			return applied, err
		}
	}
	return applied, nil
}

func (st *store) recordOf(ctx context.Context, key string) (*Record, error) {
	row := st.db.QueryRowContext(ctx, `SELECT vv, mtime, origin, hash, deleted, lost, seen, pending FROM sync_records WHERE key = ?`, key)
	r := Record{Key: key}
	var vv, lost string
	var pending sql.NullString
	err := row.Scan(&vv, &r.MTime, &r.Origin, &r.Hash, &r.Deleted, &lost, &r.seen, &pending)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(vv), &r.VV); err != nil {
		return nil, err
	}
	if lost != "" {
		r.Lost = strings.Split(lost, ",")
	}
	if pending.Valid {
		r.pending = []byte(pending.String)
	}
	return &r, nil
}

// retryPending applies records that were waiting, now that more has arrived.
func (st *store) retryPending(ctx context.Context) {
	recs, err := st.records(ctx)
	if err != nil {
		return
	}
	var waiting []Record
	for _, r := range recs {
		if r.pending != nil {
			waiting = append(waiting, *r)
		}
	}
	sortForApply(waiting)
	for _, r := range waiting {
		data := r.pending
		r.Data = data
		if err := st.apply(ctx, r, false); err != nil {
			continue
		}
		r.pending, r.Data = nil, nil
		putRecord(ctx, st.db, r)
	}
}

func (st *store) apply(ctx context.Context, r Record, conflict bool) error {
	key := r.Key
	switch {
	case strings.HasPrefix(key, kindNote):
		if r.Deleted {
			return st.notes.PurgeSynced(ctx, key[len(kindNote):])
		}
		var c notes.SyncedContent
		if err := json.Unmarshal(r.Data, &c); err != nil {
			return err
		}
		st.changedNotes = append(st.changedNotes, c.ID)
		return st.notes.ApplySyncedContent(ctx, c, conflict)
	case strings.HasPrefix(key, kindMeta):
		if r.Deleted {
			return nil // the note's text record decides whether it's gone
		}
		var m notes.SyncedMeta
		if err := json.Unmarshal(r.Data, &m); err != nil {
			return err
		}
		if err := st.notes.ApplySyncedMeta(ctx, m); errors.Is(err, notes.ErrNotFound) {
			return errWaiting
		} else if err != nil {
			return err
		}
		return nil
	case strings.HasPrefix(key, kindFolder):
		if r.Deleted {
			list, err := st.allFolders(ctx)
			if err != nil {
				return err
			}
			for _, f := range list {
				if strings.ToLower(f.Name) == key[len(kindFolder):] {
					return st.notes.DeleteSyncedFolder(ctx, f.Name)
				}
			}
			return nil
		}
		var f folderData
		if err := json.Unmarshal(r.Data, &f); err != nil {
			return err
		}
		return st.notes.ApplySyncedFolder(ctx, f.Name, f.Color)
	case strings.HasPrefix(key, kindPeer):
		return st.applyPeer(ctx, r)
	case strings.HasPrefix(key, kindTask):
		st.changedTasks = true
		return st.applyTask(ctx, r)
	case strings.HasPrefix(key, kindDone):
		st.changedTasks = true
		return st.applyDone(ctx, r)
	case strings.HasPrefix(key, kindBlock):
		st.changedSchedule = true
		return st.applyBlock(ctx, r)
	case strings.HasPrefix(key, kindCal):
		st.changedSchedule = true
		return st.applyCalendar(ctx, r)
	}
	return nil // a kind from a newer version: kept, not understood
}

func (st *store) applyPeer(ctx context.Context, r Record) error {
	if r.Deleted {
		return nil
	}
	var p peerData
	if err := json.Unmarshal(r.Data, &p); err != nil {
		return err
	}
	if p.ID == st.self {
		if p.Revoked {
			st.removed = true
		}
		return nil
	}
	// Removing a computer can't be undone by an older copy of the list.
	_, err := st.db.ExecContext(ctx,
		`INSERT INTO sync_peers (id, name, sign_key, box_key, revoked, added_at) VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET name = excluded.name, revoked = (sync_peers.revoked OR excluded.revoked)`,
		p.ID, p.Name, p.Sign, p.Box, p.Revoked, st.now().UnixMilli())
	return err
}

func (st *store) applyTask(ctx context.Context, r Record) error {
	if r.Deleted {
		rest := strings.TrimPrefix(r.Key, kindTask)
		if id, ok := strings.CutPrefix(rest, "i:"); ok {
			_, err := st.db.ExecContext(ctx, `DELETE FROM tasks WHERE id = ?`, id)
			return err
		}
		note, fp, _ := strings.Cut(strings.TrimPrefix(rest, "n:"), ":")
		_, err := st.db.ExecContext(ctx, `DELETE FROM tasks WHERE note_id = ? AND fingerprint = ?`, note, fp)
		return err
	}
	var t taskData
	if err := json.Unmarshal(r.Data, &t); err != nil {
		return err
	}
	var note any
	if t.NoteID != "" {
		var n int
		if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM notes WHERE id = ?`, t.NoteID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return errWaiting
		}
		note = t.NoteID
	}
	var due, line any
	if t.DueAt != nil {
		due = *t.DueAt
	}
	if t.SourceLine != nil {
		line = *t.SourceLine
	}
	now := st.now().UnixMilli()
	// Two computers can suggest the same task under different ids.
	if t.NoteID != "" {
		res, err := st.db.ExecContext(ctx,
			`UPDATE tasks SET id = ?, text = ?, due_at = ?, has_time = ?, done = ?, source = ?, source_line = ?, created_at = ?, updated_at = ?
			 WHERE note_id = ? AND fingerprint = ?`,
			t.ID, t.Text, due, t.HasTime, t.Done, t.Source, line, t.CreatedAt, now, t.NoteID, t.Fingerprint)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			return nil
		}
	}
	_, err := st.db.ExecContext(ctx,
		`INSERT INTO tasks (id, note_id, fingerprint, text, due_at, has_time, done, source, source_line, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET text = excluded.text, due_at = excluded.due_at, has_time = excluded.has_time, done = excluded.done,
		   source = excluded.source, source_line = excluded.source_line, updated_at = excluded.updated_at`,
		t.ID, note, t.Fingerprint, t.Text, due, t.HasTime, t.Done, t.Source, line, t.CreatedAt, now)
	return err
}

func (st *store) applyDone(ctx context.Context, r Record) error {
	if r.Deleted {
		return nil
	}
	var d doneData
	if err := json.Unmarshal(r.Data, &d); err != nil {
		return err
	}
	res, err := st.db.ExecContext(ctx, `UPDATE tasks SET done = ?, updated_at = ? WHERE note_id = ? AND fingerprint = ? AND source = 'extracted'`,
		d.Done, st.now().UnixMilli(), d.NoteID, d.Fingerprint)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errWaiting // the note's tasks haven't been worked out here yet
	}
	return nil
}

func (st *store) applyBlock(ctx context.Context, r Record) error {
	if r.Deleted {
		_, err := st.db.ExecContext(ctx, `DELETE FROM schedule_blocks WHERE id = ?`, r.Key[len(kindBlock):])
		return err
	}
	var b blockData
	if err := json.Unmarshal(r.Data, &b); err != nil {
		return err
	}
	_, err := st.db.ExecContext(ctx,
		`INSERT INTO schedule_blocks (id, title, weekday, start_min, end_min, folder, valid_from, valid_until) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET title = excluded.title, weekday = excluded.weekday, start_min = excluded.start_min, end_min = excluded.end_min,
		   folder = excluded.folder, valid_from = excluded.valid_from, valid_until = excluded.valid_until`,
		b.ID, b.Title, b.Weekday, b.StartMin, b.EndMin, b.Folder, b.ValidFrom, b.ValidUntil)
	return err
}

func (st *store) applyCalendar(ctx context.Context, r Record) error {
	tx, err := st.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_events WHERE source = ?`, r.Key[len(kindCal):]); err != nil {
		return err
	}
	if !r.Deleted {
		var c calendarData
		if err := json.Unmarshal(r.Data, &c); err != nil {
			return err
		}
		for _, e := range c.Events {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO calendar_events (id, source, uid, title, start_at, end_at, folder) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				e.ID, c.Source, e.UID, e.Title, e.StartAt, e.EndAt, e.Folder); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// mediaRefs lists the stored files this computer's notes show.
func (st *store) mediaRefs(ctx context.Context) ([]string, error) {
	rows, err := st.db.QueryContext(ctx, `SELECT body FROM notes WHERE instr(body, '/media/') > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	var out []string
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		for _, name := range media.Refs(body) {
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out, rows.Err()
}

// missingMedia lists files this computer's notes show but doesn't have yet.
func (st *store) missingMedia(ctx context.Context) ([]string, error) {
	refs, err := st.mediaRefs(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(refs, func(name string) bool {
		p, ok := st.media.Path(name)
		return !ok || fileExists(p)
	}), nil
}

// usedMedia lists the files this computer's notes show and it has.
func (st *store) usedMedia(ctx context.Context) ([]string, error) {
	refs, err := st.mediaRefs(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(refs, func(name string) bool {
		p, ok := st.media.Path(name)
		return !ok || !fileExists(p)
	}), nil
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}
