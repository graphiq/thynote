package notes

import (
	"encoding/json"
	"strings"
)

// node mirrors the subset of the TipTap/ProseMirror JSON schema we care about.
type node struct {
	Type    string         `json:"type"`
	Text    string         `json:"text,omitempty"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Content []node         `json:"content,omitempty"`
	Marks   []struct {
		Type string `json:"type"`
	} `json:"marks,omitempty"`
}

// scriptPrefix keeps exponents and indices readable in plain text, so
// search and the assistant see "R^2" and "H_2", not "R2" and "H2".
func scriptPrefix(n node) string {
	for _, m := range n.Marks {
		switch m.Type {
		case "superscript":
			return "^"
		case "subscript":
			return "_"
		}
	}
	return ""
}

// PlainText flattens a TipTap JSON document into line-oriented text.
// Task items keep a "[ ] " / "[x] " prefix so downstream consumers
// (task extraction, the agent) can see checkbox state.
func PlainText(body string) string {
	if strings.TrimSpace(body) == "" {
		return ""
	}
	var root node
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return ""
	}
	var b strings.Builder
	writeBlock(&b, root)
	return strings.TrimSpace(b.String())
}

func writeBlock(b *strings.Builder, n node) {
	switch n.Type {
	case "text":
		if p := scriptPrefix(n); p != "" && strings.ContainsAny(n.Text, " +-") {
			b.WriteString(p + "{" + n.Text + "}")
		} else {
			b.WriteString(p + n.Text)
		}
		return
	case "hardBreak":
		b.WriteByte('\n')
		return
	case "mention": // a link to another note
		if label, _ := n.Attrs["label"].(string); label != "" {
			b.WriteString("@" + label)
		}
		return
	case "taskItem":
		if checked, _ := n.Attrs["checked"].(bool); checked {
			b.WriteString("[x] ")
		} else {
			b.WriteString("[ ] ")
		}
	case "listItem":
		b.WriteString("- ")
	case "heading":
		b.WriteString("# ")
	case "media": // searchable by file name
		if name, _ := n.Attrs["name"].(string); name != "" {
			b.WriteString("[" + name + "]\n")
		}
		return
	}
	for _, c := range n.Content {
		writeBlock(b, c)
	}
	switch n.Type {
	case "paragraph", "heading", "codeBlock", "blockquote", "horizontalRule":
		b.WriteByte('\n')
	}
}

// DocFromText builds a TipTap document from simple markdown-ish text.
// Used when the agent writes notes; supports headings, task lines and
// bullet lines, which covers what models reliably produce.
func DocFromText(text string) string {
	doc := node{Type: "doc"}
	var list *node
	flush := func() {
		if list != nil {
			doc.Content = append(doc.Content, *list)
			list = nil
		}
	}
	para := func(s string) node {
		p := node{Type: "paragraph"}
		if s != "" {
			p.Content = []node{{Type: "text", Text: s}}
		}
		return p
	}
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "- [ ] "), strings.HasPrefix(line, "- [x] "), strings.HasPrefix(line, "[ ] "), strings.HasPrefix(line, "[x] "):
			trimmed := strings.TrimPrefix(line, "- ")
			checked := strings.HasPrefix(trimmed, "[x]")
			if list == nil || list.Type != "taskList" {
				flush()
				list = &node{Type: "taskList"}
			}
			list.Content = append(list.Content, node{
				Type:    "taskItem",
				Attrs:   map[string]any{"checked": checked},
				Content: []node{para(strings.TrimSpace(trimmed[3:]))},
			})
		case strings.HasPrefix(line, "- "), strings.HasPrefix(line, "* "):
			if list == nil || list.Type != "bulletList" {
				flush()
				list = &node{Type: "bulletList"}
			}
			list.Content = append(list.Content, node{Type: "listItem", Content: []node{para(line[2:])}})
		case strings.HasPrefix(line, "#"):
			flush()
			level := len(line) - len(strings.TrimLeft(line, "#"))
			if level > 3 {
				level = 3
			}
			h := node{Type: "heading", Attrs: map[string]any{"level": level}}
			if t := strings.TrimSpace(strings.TrimLeft(line, "#")); t != "" {
				h.Content = []node{{Type: "text", Text: t}}
			}
			doc.Content = append(doc.Content, h)
		default:
			flush()
			doc.Content = append(doc.Content, para(line))
		}
	}
	flush()
	out, _ := json.Marshal(doc)
	return string(out)
}
