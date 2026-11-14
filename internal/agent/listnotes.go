package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"thynote/internal/notes"
)

// listNotes answers questions search can't: what changed recently, and
// which notes are written in which alphabet ("notes with Arabic in them").
func listNotes(d Deps) Tool {
	type in struct {
		Edited  string `json:"edited"`
		Days    int    `json:"updated_within_days"` // older argument names, still read
		Hours   int    `json:"updated_within_hours"`
		Minutes int    `json:"updated_within_minutes"`
		Script  string `json:"written_in"`
		Folder  string `json:"folder"`
		Limit   int    `json:"limit"`
	}
	const scanCap = 1000 // notes read per call; plenty for a personal notes app
	return Tool{
		Name: "list_notes", Effect: Read, Egress: true,
		Description: "List notes newest first, with the writing systems each one uses (Arabic, Latin, Cyrillic, Greek, Hebrew, Chinese/Japanese). " +
			"Filter by when they were edited, by writing system, or by folder. " +
			`Use it for "which notes did I edit yesterday", "what's in my Physics folder" or "which notes have Arabic in them". ` +
			"It shows titles and one line each, so it can't answer what notes say: use search_notes for that.",
		Params: `{"type":"object","properties":{` +
			`"edited":{"type":"string","description":"only notes last edited then, in words: \"today\", \"yesterday\", \"last 2 hours\", \"this week\", \"Monday\", \"October\", a date or a range; omit for any time"},` +
			`"written_in":{"type":"string","enum":["Arabic","Latin","Cyrillic","Greek","Hebrew","Chinese/Japanese"],"description":"only notes containing this writing system"},` +
			`"folder":{"type":"string","description":"only notes in this folder or its subfolders"},` +
			`"limit":{"type":"integer","description":"default 20"}}}`,
		Describe: func(_ context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			parts := []string{"List notes"}
			if a.Script != "" {
				parts = append(parts, "with "+a.Script)
			}
			if a.Edited != "" {
				parts = append(parts, "edited "+a.Edited)
			} else if w := window(a.Minutes, a.Hours, a.Days); w > 0 {
				parts = append(parts, "edited in the last "+humanSpan(w))
			}
			if a.Folder != "" {
				parts = append(parts, "in "+a.Folder)
			}
			return strings.Join(parts, " ")
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			if a.Limit <= 0 || a.Limit > 50 {
				a.Limit = 20
			}
			now := clock()
			span, err := parseSpan(a.Edited, now, past)
			if err != nil {
				return Result{}, err
			}
			if w := window(a.Minutes, a.Hours, a.Days); span.Open() && w > 0 {
				span = Span{From: now.Add(-w), Label: "in the last " + humanSpan(w)}
			}
			var since int64
			if !span.From.IsZero() {
				since = span.From.UnixMilli()
			}
			all, err := d.Notes.Scan(ctx, since, scanCap)
			if err != nil {
				return Result{}, err
			}
			// "Physics" means School/Physics, like everywhere else; an ambiguous
			// name ("Math": School/Math and Work/Math) lists them all.
			var folders []string
			if a.Folder != "" {
				path, _, choices := resolveFolder(ctx, d, a.Folder)
				folders = append(choices, path)
			}
			var b strings.Builder
			var refs []Ref
			matched := 0
			for _, n := range all {
				if len(folders) > 0 && !inAny(n.Folder, folders) {
					continue
				}
				if !span.To.IsZero() && !time.UnixMilli(n.UpdatedAt).Before(span.To) {
					continue
				}
				var excerpt string
				if a.Script != "" {
					// Show the matching line, so the answer can point at it.
					if excerpt = notes.FirstLineIn(n.Text, a.Script); excerpt == "" {
						continue
					}
				} else {
					excerpt, _, _ = strings.Cut(strings.TrimSpace(n.Text), "\n")
				}
				if matched++; len(refs) == a.Limit {
					continue // keep counting, so the reply can say how many there are
				}
				fmt.Fprintf(&b, "- id=%s title=%q folder=%q updated=%s written_in=%q\n  %s\n",
					n.ID, orUntitled(n.Title), n.Folder, editedAt(n.UpdatedAt),
					strings.Join(notes.Scripts(n.Text), ", "), clipText(excerpt, 160))
				refs = append(refs, Ref{NoteID: n.ID, Title: n.Title, Role: "found"})
			}
			when := ""
			if !span.Open() {
				when = " edited " + span.Label
			}
			if len(refs) == 0 {
				return Result{Output: "No notes" + when + " match."}, nil
			}
			head := fmt.Sprintf("%d note(s)%s, newest first:\n", matched, when)
			if matched > len(refs) {
				head = fmt.Sprintf("%d note(s)%s; the newest %d are shown (raise limit, up to 50):\n", matched, when, len(refs))
			}
			return Result{Output: head + b.String(), Refs: refs}, nil
		},
	}
}

// clipText shortens s to at most n characters (not bytes: Arabic is multi-byte).
func clipText(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// inAny reports whether folder is one of paths or inside one of them.
func inAny(folder string, paths []string) bool {
	f := strings.ToLower(folder)
	for _, p := range paths {
		p = strings.ToLower(p)
		if p != "" && (f == p || strings.HasPrefix(f, p+"/")) {
			return true
		}
	}
	return false
}

// window is the time span the filters ask for (the smallest one given).
func window(minutes, hours, days int) time.Duration {
	switch {
	case minutes > 0:
		return time.Duration(minutes) * time.Minute
	case hours > 0:
		return time.Duration(hours) * time.Hour
	case days > 0:
		return time.Duration(days) * 24 * time.Hour
	}
	return 0
}

func humanSpan(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

// editedAt gives the time and how long ago, "2026-11-13 14:02 (12 min ago)":
// small models misjudge elapsed time from a timestamp alone.
func editedAt(ms int64) string {
	t := time.UnixMilli(ms)
	ago := time.Since(t)
	var rel string
	switch {
	case ago < time.Minute:
		rel = "just now"
	case ago < time.Hour:
		rel = fmt.Sprintf("%d min ago", int(ago.Minutes()))
	case ago < 24*time.Hour:
		rel = fmt.Sprintf("%d h ago", int(ago.Hours()))
	default:
		rel = fmt.Sprintf("%d days ago", int(ago.Hours()/24))
	}
	return t.Format("2006-01-02 15:04") + " (" + rel + ")"
}
