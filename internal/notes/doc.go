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
	Marks   []mark         `json:"marks,omitempty"`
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

// DocFromText builds a TipTap document from markdown-ish text: what the
// assistant writes when it creates or edits notes (markdown.go).
func DocFromText(text string) string {
	out, _ := json.Marshal(node{Type: "doc", Content: blocksFromText(text)})
	return string(out)
}
