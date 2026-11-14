package notes

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Markdown renders a note as the Markdown the assistant reads and writes:
// headings keep their level, lists their kind, code blocks their fences and
// text its bold/italic/code/links. Text the assistant edits round-trips
// through blocksFromText, so what it reads is what it can write back.
// Images render as "![name](attachment)" and mentions as "@Title"; a
// rewrite puts the originals back (Rewrite).
func Markdown(body string) string {
	if strings.TrimSpace(body) == "" {
		return ""
	}
	var root node
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return ""
	}
	return joinBlocks(root.Content)
}

func joinBlocks(blocks []node) string {
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if s := blockMD(b); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n\n")
}

// blockMD renders one top-level block. Empty paragraphs render as "".
func blockMD(n node) string {
	switch n.Type {
	case "paragraph":
		return inlineMD(n.Content)
	case "heading":
		level := 1
		if l, ok := n.Attrs["level"].(float64); ok {
			level = int(l)
		} else if l, ok := n.Attrs["level"].(int); ok {
			level = l
		}
		return strings.Repeat("#", max(1, min(level, 3))) + " " + inlineMD(n.Content)
	case "codeBlock":
		lang, _ := n.Attrs["language"].(string)
		return "```" + lang + "\n" + rawText(n) + "\n```"
	case "horizontalRule":
		return "---"
	case "blockquote":
		var lines []string
		for _, line := range strings.Split(joinBlocks(n.Content), "\n") {
			lines = append(lines, strings.TrimRight("> "+line, " "))
		}
		return strings.Join(lines, "\n")
	case "bulletList", "orderedList", "taskList":
		return listMD(n)
	case "media":
		name, _ := n.Attrs["name"].(string)
		return mediaMD(name)
	}
	// Anything else: its text, so nothing is hidden from the reader.
	var b strings.Builder
	writeBlock(&b, n)
	return strings.TrimSpace(b.String())
}

func mediaMD(name string) string {
	if name == "" {
		name = "attachment"
	}
	return "![" + name + "](attachment)"
}

func listMD(n node) string {
	num := 1
	if s, ok := n.Attrs["start"].(float64); ok && s > 0 {
		num = int(s)
	}
	var lines []string
	for _, item := range n.Content {
		prefix := "- "
		switch {
		case n.Type == "orderedList":
			prefix = fmt.Sprintf("%d. ", num)
			num++
		case item.Type == "taskItem":
			if checked, _ := item.Attrs["checked"].(bool); checked {
				prefix = "- [x] "
			} else {
				prefix = "- [ ] "
			}
		}
		for i, child := range item.Content {
			text := blockMD(child)
			if i == 0 {
				lines = append(lines, prefix+indentRest(text, "  "))
			} else {
				lines = append(lines, "  "+indentRest(text, "  "))
			}
		}
		if len(item.Content) == 0 {
			lines = append(lines, strings.TrimRight(prefix, " "))
		}
	}
	return strings.Join(lines, "\n")
}

func indentRest(s, pad string) string {
	return strings.ReplaceAll(s, "\n", "\n"+pad)
}

func rawText(n node) string {
	var b strings.Builder
	for _, c := range n.Content {
		if c.Type == "text" {
			b.WriteString(c.Text)
		} else if c.Type == "hardBreak" {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// inlineMD renders a paragraph's content with Markdown marks.
func inlineMD(nodes []node) string {
	var b strings.Builder
	for _, n := range nodes {
		switch n.Type {
		case "text":
			b.WriteString(markedText(n))
		case "hardBreak":
			b.WriteByte('\n')
		case "mention":
			if label, _ := n.Attrs["label"].(string); label != "" {
				b.WriteString("@" + label)
			}
		}
	}
	return b.String()
}

// markedText wraps one text node in its marks. Spaces at the edges stay
// outside the markers ("**a** b", not "**a **b"), which Markdown needs.
func markedText(n node) string {
	text := n.Text
	core := strings.TrimSpace(text)
	if core == "" || len(n.Marks) == 0 {
		return text
	}
	lead := text[:strings.Index(text, core)]
	trail := text[len(lead)+len(core):]
	var href string
	var code, bold, italic, strike bool
	prefix := ""
	for _, m := range n.Marks {
		switch m.Type {
		case "code":
			code = true
		case "bold":
			bold = true
		case "italic":
			italic = true
		case "strike":
			strike = true
		case "link":
			href, _ = m.Attrs["href"].(string)
		case "superscript":
			prefix = "^"
		case "subscript":
			prefix = "_"
		}
	}
	if prefix != "" && strings.ContainsAny(core, " +-") {
		core = prefix + "{" + core + "}"
	} else {
		core = prefix + core
	}
	if code {
		core = "`" + core + "`"
	}
	if href != "" { // innermost after code: "**[x](url)**" parses back, "[**x**](url)" doesn't
		core = "[" + core + "](" + href + ")"
	}
	if strike {
		core = "~~" + core + "~~"
	}
	if italic {
		core = "*" + core + "*"
	}
	if bold {
		core = "**" + core + "**"
	}
	return lead + core + trail
}

// roundTrips reports whether rebuilding a block from its Markdown gives the
// same block back (no formatting the Markdown can't express, like nested
// lists or a quote spanning lines). Only such blocks are rebuilt by edits.
func roundTrips(b node) bool {
	if hasOpaque(b) {
		return false
	}
	md := blockMD(b)
	if md == "" {
		return b.Type == "paragraph" // an empty line; dropping it loses nothing
	}
	return joinBlocks(blocksFromText(md)) == md
}
