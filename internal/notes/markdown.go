package notes

import (
	"regexp"
	"strings"
)

// Markdown the assistant writes becomes real formatting in the note, so a
// reply like "**Fast:** works offline" shows as bold, not as asterisks.
// Covered: **bold**, __bold__, *italic*, _italic_, ~~strike~~, `code`,
// [links](https://…). Anything unmatched stays as typed, and so do formulas.

type mark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

var inlineToken = regexp.MustCompile(
	"(\\*\\*[^\\n]+?\\*\\*)" + // **bold** (may hold *italic*)
		"|(__[^\\n]+?__)" + // __bold__
		"|(~~[^~\\n]+?~~)" + // ~~strike~~
		"|(`[^`\\n]+?`)" + // `code`
		"|(\\[[^\\]\\n]+\\]\\((?:https?://|mailto:)[^)\\s]+\\))" + // [text](url)
		"|((?:^|[^\\w*])\\*[^*\\s][^*\\n]*?\\*)" + // *italic*, not inside words
		"|((?:^|[^\\w_])_[^_\\s][^_\\n]*?_(?:[^\\w]|$))", // _italic_, not snake_case
)

// A formula's * and _ are LaTeX, not formatting. What counts as one is the
// same as in the editor, which draws it (frontend/…/editor/math.ts).
var (
	mathToken = regexp.MustCompile(`\\\$|\$\$[^\n]+?\$\$|\\\[[^\n]+?\\\]|\\\([^\n]+?\\\)|\$(?:\\[^\n]|[^$\\\n])+\$`)
	price     = regexp.MustCompile(`^\$\d[\d.,]*[kKmM]?\s+[A-Za-z]{2}`) // "$5 and 10$"
)

// findMath returns where the first formula in s starts and ends, or -1.
func findMath(s string) (start, end int) {
	for off := 0; off < len(s); {
		loc := mathToken.FindStringIndex(s[off:])
		if loc == nil {
			break
		}
		start, end = off+loc[0], off+loc[1]
		tok := s[start:end]
		switch {
		case tok == `\$`: // a literal dollar
			off = end
			continue
		case tok[0] == '\\', strings.HasPrefix(tok, "$$"):
			return start, end
		}
		body := tok[1 : len(tok)-1]
		digitNext := end < len(s) && s[end] >= '0' && s[end] <= '9'
		if strings.TrimSpace(body) == body && !digitNext && !price.MatchString(tok) {
			return start, end
		}
		off = start + 1
	}
	return -1, -1
}

// mathBlock joins a formula written over several lines, with $$ (or \[ \])
// around it, into one line: LaTeX reads a line break as a space. It returns
// the index of the last line, or false if lines[i] doesn't open one.
func mathBlock(lines []string, i int) (string, int, bool) {
	first := strings.TrimSpace(lines[i])
	end := "$$"
	if strings.HasPrefix(first, `\[`) {
		end = `\]`
	} else if !strings.HasPrefix(first, "$$") {
		return "", 0, false
	}
	if strings.Contains(first[2:], end) {
		return "", 0, false // closed on its own line: inline has it
	}
	parts := []string{first}
	for j := i + 1; j < len(lines) && j < i+40; j++ {
		line := strings.TrimSpace(lines[j])
		if line != "" {
			parts = append(parts, line)
		}
		if at := strings.Index(line, end); at >= 0 {
			return strings.Join(parts, " "), j, at+2 == len(line)
		}
	}
	return "", 0, false
}

var linkParts = regexp.MustCompile(`^\[([^\]]+)\]\(([^)]+)\)$`)

// inline turns one line of markdown into text nodes, each carrying base
// marks plus whatever formatting the markdown asked for.
func inline(s string, base []mark) []node {
	var out []node
	add := func(text string, marks []mark) {
		if text == "" {
			return
		}
		all := append(append([]mark{}, base...), marks...)
		out = append(out, node{Type: "text", Text: text, Marks: all})
	}
	for s != "" {
		loc := inlineToken.FindStringSubmatchIndex(s)
		if from, to := findMath(s); from >= 0 && (loc == nil || from <= loc[0]) {
			add(s[:to], nil)
			s = s[to:]
			continue
		}
		if loc == nil {
			add(s, nil)
			break
		}
		start, end := loc[0], loc[1]
		tok := s[start:end]
		// The italic patterns may have eaten one leading/trailing guard
		// character; give it back to the surrounding text.
		lead, trail := "", ""
		if loc[12] >= 0 || loc[14] >= 0 {
			if i := strings.IndexAny(tok, "*_"); i > 0 {
				lead, tok = tok[:i], tok[i:]
			}
			if last := tok[len(tok)-1]; last != '*' && last != '_' {
				trail, tok = tok[len(tok)-1:], tok[:len(tok)-1]
			}
		}
		add(s[:start]+lead, nil)
		switch {
		case strings.HasPrefix(tok, "**"), strings.HasPrefix(tok, "__"):
			out = append(out, inline(tok[2:len(tok)-2], append(append([]mark{}, base...), mark{Type: "bold"}))...)
		case strings.HasPrefix(tok, "~~"):
			out = append(out, inline(tok[2:len(tok)-2], append(append([]mark{}, base...), mark{Type: "strike"}))...)
		case strings.HasPrefix(tok, "`"):
			add(tok[1:len(tok)-1], []mark{{Type: "code"}})
		case strings.HasPrefix(tok, "["):
			if m := linkParts.FindStringSubmatch(tok); m != nil {
				add(m[1], []mark{{Type: "link", Attrs: map[string]any{"href": m[2]}}})
			} else {
				add(tok, nil)
			}
		default: // *italic* or _italic_
			out = append(out, inline(tok[1:len(tok)-1], append(append([]mark{}, base...), mark{Type: "italic"}))...)
		}
		s = trail + s[end:]
	}
	return mergeText(out)
}

// mergeText joins neighbouring text nodes that carry the same marks.
func mergeText(nodes []node) []node {
	var out []node
	for _, n := range nodes {
		if k := len(out) - 1; k >= 0 && n.Type == "text" && out[k].Type == "text" && sameMarks(out[k].Marks, n.Marks) {
			out[k].Text += n.Text
			continue
		}
		out = append(out, n)
	}
	return out
}

func sameMarks(a, b []mark) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Type != b[i].Type || a[i].Attrs["href"] != b[i].Attrs["href"] {
			return false
		}
	}
	return true
}

var (
	numbered = regexp.MustCompile(`^\d+[.)]\s+`)
	rule     = regexp.MustCompile(`^(-{3,}|\*{3,}|_{3,})$`)
)

// blocksFromText parses markdown-ish text into block nodes: headings,
// bullet, numbered and task lists, quotes, code fences, rules, paragraphs.
func blocksFromText(text string) []node {
	var blocks []node
	var list *node
	flush := func() {
		if list != nil {
			blocks = append(blocks, *list)
			list = nil
		}
	}
	para := func(s string) node {
		p := node{Type: "paragraph"}
		p.Content = inline(s, nil)
		return p
	}
	listOf := func(kind string) {
		if list == nil || list.Type != kind {
			flush()
			list = &node{Type: kind}
		}
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if tex, last, ok := mathBlock(lines, i); ok {
			flush()
			blocks = append(blocks, node{Type: "paragraph", Content: []node{{Type: "text", Text: tex}}})
			i = last
			continue
		}
		switch {
		case strings.HasPrefix(line, "```"): // fenced code: kept verbatim
			flush()
			lang := strings.TrimSpace(strings.TrimPrefix(line, "```"))
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				code = append(code, strings.TrimRight(lines[i], " \t"))
			}
			cb := node{Type: "codeBlock"}
			if lang != "" {
				cb.Attrs = map[string]any{"language": lang}
			}
			if c := strings.Join(code, "\n"); c != "" {
				cb.Content = []node{{Type: "text", Text: c}}
			}
			blocks = append(blocks, cb)
		case strings.HasPrefix(line, "- [ ] "), strings.HasPrefix(line, "- [x] "), strings.HasPrefix(line, "[ ] "), strings.HasPrefix(line, "[x] "):
			trimmed := strings.TrimPrefix(line, "- ")
			listOf("taskList")
			list.Content = append(list.Content, node{
				Type:    "taskItem",
				Attrs:   map[string]any{"checked": strings.HasPrefix(trimmed, "[x]")},
				Content: []node{para(strings.TrimSpace(trimmed[3:]))},
			})
		case rule.MatchString(line):
			flush()
			blocks = append(blocks, node{Type: "horizontalRule"})
		case strings.HasPrefix(line, "- "), strings.HasPrefix(line, "* "), strings.HasPrefix(line, "• "):
			listOf("bulletList")
			_, rest, _ := strings.Cut(line, " ")
			list.Content = append(list.Content, node{Type: "listItem", Content: []node{para(rest)}})
		case numbered.MatchString(line):
			listOf("orderedList")
			list.Content = append(list.Content, node{Type: "listItem", Content: []node{para(numbered.ReplaceAllString(line, ""))}})
		case strings.HasPrefix(line, "> ") || line == ">":
			flush()
			blocks = append(blocks, node{Type: "blockquote", Content: []node{para(strings.TrimSpace(strings.TrimPrefix(line, ">")))}})
		case strings.HasPrefix(line, "#"):
			flush()
			level := min(len(line)-len(strings.TrimLeft(line, "#")), 3)
			h := node{Type: "heading", Attrs: map[string]any{"level": level}}
			h.Content = inline(strings.TrimSpace(strings.TrimLeft(line, "#")), nil)
			blocks = append(blocks, h)
		case line == "": // a blank line separates blocks, as in Markdown; it isn't an empty paragraph
			flush()
		default:
			flush()
			blocks = append(blocks, para(line))
		}
	}
	flush()
	// Drop leading/trailing empty paragraphs the text's blank lines made.
	for len(blocks) > 0 && isEmptyPara(blocks[0]) {
		blocks = blocks[1:]
	}
	for len(blocks) > 0 && isEmptyPara(blocks[len(blocks)-1]) {
		blocks = blocks[:len(blocks)-1]
	}
	return blocks
}

func isEmptyPara(n node) bool { return n.Type == "paragraph" && len(n.Content) == 0 }
