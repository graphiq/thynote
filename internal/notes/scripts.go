package notes

import (
	"context"
	"strings"
	"unicode"
)

// Writing systems the assistant can tell apart, so it can answer "which notes
// have Arabic in them?" (search matches words and meaning, not alphabets).
var scripts = []struct {
	Name  string
	Table *unicode.RangeTable
}{
	{"Arabic", unicode.Arabic},
	{"Latin", unicode.Latin},
	{"Cyrillic", unicode.Cyrillic},
	{"Greek", unicode.Greek},
	{"Hebrew", unicode.Hebrew},
	{"Chinese/Japanese", unicode.Han},
}

// minLetters ignores stray characters (one Greek "π" doesn't make a Greek note).
const minLetters = 3

// Scripts lists the writing systems text uses, most-used first.
func Scripts(text string) []string {
	counts := make([]int, len(scripts))
	for _, r := range text {
		if !unicode.IsLetter(r) {
			continue
		}
		for i, s := range scripts {
			if unicode.Is(s.Table, r) {
				counts[i]++
				break
			}
		}
	}
	var out []string
	for len(out) < len(scripts) {
		best := -1
		for i, c := range counts {
			if c >= minLetters && (best < 0 || c > counts[best]) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		out = append(out, scripts[best].Name)
		counts[best] = 0
	}
	return out
}

// FirstLineIn returns the first line of text written (partly) in script,
// for showing where, say, the Arabic is. "" if none.
func FirstLineIn(text, script string) string {
	var table *unicode.RangeTable
	for _, s := range scripts {
		if strings.EqualFold(s.Name, script) {
			table = s.Table
		}
	}
	if table == nil {
		return ""
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.IndexFunc(line, func(r rune) bool { return unicode.Is(table, r) }) >= 0 {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

// Plain is a note's text with what lists need, for scanning many notes.
type Plain struct {
	ID        string
	Title     string
	Folder    string
	Text      string
	UpdatedAt int64
}

// Scan returns notes updated at or after since (unix ms, 0 = any time),
// newest first, with their full text. limit caps how many are read.
func (s *Service) Scan(ctx context.Context, since int64, limit int) ([]Plain, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT n.id, n.title, COALESCE(f.name, ''), n.plain, n.updated_at`+noteFrom+
			`WHERE n.deleted_at IS NULL AND n.updated_at >= ? ORDER BY n.updated_at DESC LIMIT ?`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Plain
	for rows.Next() {
		var p Plain
		if err := rows.Scan(&p.ID, &p.Title, &p.Folder, &p.Text, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
