// Package syncer keeps a user's own computers in step, with no account and
// no server: directly over the local network, or through a USB drive.
//
// Everything synced is a record: a note's text, where a note is filed, a
// folder, a task, a schedule block. Each record carries a version vector (how
// many edits each computer has made to it), so a computer can tell a newer
// version from one edited somewhere else at the same time. When both edited,
// the later edit wins on every computer, and the losing text stays in that
// note's version history. Nothing derived (search index, tasks found in a
// note's text) is synced: each computer works it out from the note.
package syncer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
)

// VV is a version vector: replica → number of edits it has made.
type VV map[string]uint64

// Order of two version vectors.
const (
	same = iota
	older
	newer
	concurrent
)

// compare says how a relates to b.
func (a VV) compare(b VV) int {
	ahead, behind := false, false
	for r, n := range a {
		if n > b[r] {
			ahead = true
		}
	}
	for r, n := range b {
		if n > a[r] {
			behind = true
		}
	}
	switch {
	case ahead && behind:
		return concurrent
	case ahead:
		return newer
	case behind:
		return older
	}
	return same
}

func (a VV) merged(b VV) VV {
	out := make(VV, len(a)+len(b))
	for r, n := range a {
		out[r] = n
	}
	for r, n := range b {
		out[r] = max(out[r], n)
	}
	return out
}

// Record is one synced thing. Data travels only when asked for.
type Record struct {
	Key     string          `json:"k"`
	VV      VV              `json:"v"`
	MTime   int64           `json:"m"`
	Origin  string          `json:"o"`
	Hash    string          `json:"h,omitempty"`
	Deleted bool            `json:"d,omitempty"`
	Lost    []string        `json:"l,omitempty"`
	Data    json.RawMessage `json:"b,omitempty"`

	seen    int64  // local only: the note's updated_at when last hashed
	pending []byte // local only: content waiting for what it depends on
}

// wins says whether a beats b when both were edited at once. Every computer
// reaches the same answer, whichever it hears about first.
func (a Record) wins(b Record) bool {
	if a.MTime != b.MTime {
		return a.MTime > b.MTime
	}
	if a.Origin != b.Origin {
		return a.Origin > b.Origin
	}
	return a.Hash > b.Hash
}

// What to do with a record another computer has.
type verdict int

const (
	ignore    verdict = iota // nothing new
	take                     // use its content
	mergeOnly                // keep what's here, remember what was seen
)

// decide compares a remote record with what's here. The returned record is
// what this computer should store: for take it still needs its Data.
func decide(local *Record, remote Record) (verdict, Record, bool) {
	if local == nil {
		return take, remote, false
	}
	switch remote.VV.compare(local.VV) {
	case same, older:
		return ignore, *local, false
	case newer:
		// Someone else already settled a conflict this copy lost.
		return take, remote, local.Hash != "" && slices.Contains(remote.Lost, local.Hash)
	}
	joined := local.VV.merged(remote.VV)
	lost := union(local.Lost, remote.Lost)
	if local.Hash == remote.Hash && local.Deleted == remote.Deleted {
		out := *local
		if remote.wins(*local) {
			out.MTime, out.Origin = remote.MTime, remote.Origin
		}
		out.VV, out.Lost = joined, lost
		return mergeOnly, out, false
	}
	if remote.wins(*local) {
		out := remote
		out.VV, out.Lost = joined, addLost(lost, local.Hash)
		return take, out, true
	}
	out := *local
	out.VV, out.Lost = joined, addLost(lost, remote.Hash)
	return mergeOnly, out, false
}

const maxLost = 8

func union(a, b []string) []string {
	out := slices.Clone(a)
	for _, h := range b {
		out = addLost(out, h)
	}
	return out
}

// addLost keeps the list sorted, so computers that merged in a different
// order still hold the same record.
func addLost(list []string, h string) []string {
	if h == "" || slices.Contains(list, h) {
		return list
	}
	out := append(slices.Clone(list), h)
	slices.Sort(out)
	if len(out) > maxLost {
		out = out[len(out)-maxLost:]
	}
	return out
}

func hashOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

// Kinds of record, by key prefix.
const (
	kindFolder = "folder:"
	kindNote   = "note:"
	kindMeta   = "meta:"
	kindPeer   = "peer:"
	kindTask   = "task:"
	kindDone   = "done:"
	kindBlock  = "block:"
	kindCal    = "cal:"
)

// applyOrder sorts records so what others depend on arrives first. A deleted
// folder goes last, deepest first: the notes leaving it have to move before
// it can go.
func applyOrder(r Record) int {
	switch {
	case strings.HasPrefix(r.Key, kindFolder) && r.Deleted:
		return 9
	case strings.HasPrefix(r.Key, kindFolder):
		return 0
	case strings.HasPrefix(r.Key, kindPeer):
		return 1
	case strings.HasPrefix(r.Key, kindNote):
		return 2
	case strings.HasPrefix(r.Key, kindMeta):
		return 3
	case strings.HasPrefix(r.Key, kindTask):
		return 4
	case strings.HasPrefix(r.Key, kindDone):
		return 5
	}
	return 6
}

func sortForApply(rs []Record) {
	slices.SortStableFunc(rs, func(a, b Record) int {
		if x, y := applyOrder(a), applyOrder(b); x != y {
			return x - y
		}
		if applyOrder(a) == 9 {
			return len(b.Key) - len(a.Key)
		}
		return strings.Compare(a.Key, b.Key)
	})
}
