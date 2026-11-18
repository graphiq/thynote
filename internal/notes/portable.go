package notes

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// Import and export helpers: Markdown files in, Markdown files out.

// imageLine is a line holding only an image: ![alt](target "title").
var imageLine = regexp.MustCompile(`^!\[([^\]]*)\]\(<?([^)>\s]+)>?(?:\s+"[^"]*")?\)$`)

// MediaAttrs is what an imported file becomes in a note: the media block's
// attributes (src, kind, name, size), from media.Store.Save.
type MediaAttrs struct {
	Src, Kind, Name string
	Size            int64
}

// DocFromMarkdown builds a note body from a Markdown file. Lines that hold
// only an image become media blocks when file resolves the target (a local
// file it stored); otherwise the line is kept as text.
func DocFromMarkdown(text string, file func(alt, target string) (MediaAttrs, bool)) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	found := map[string]MediaAttrs{}
	for i, line := range lines {
		m := imageLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil || file == nil {
			continue
		}
		if a, ok := file(m[1], m[2]); ok {
			key := "\x00media:" + strconv.Itoa(i)
			found[key] = a
			lines[i] = "\n" + key + "\n" // its own block
		}
	}
	blocks := blocksFromText(strings.Join(lines, "\n"))
	for i, b := range blocks {
		if b.Type == "paragraph" && len(b.Content) == 1 && b.Content[0].Type == "text" {
			if a, ok := found[b.Content[0].Text]; ok {
				blocks[i] = node{Type: "media", Attrs: map[string]any{"src": a.Src, "kind": a.Kind, "name": a.Name, "size": a.Size}}
			}
		}
	}
	out, _ := json.Marshal(node{Type: "doc", Content: blocks})
	return string(out)
}

// MediaRef is a media block found in a note: its file and display name.
type MediaRef struct{ Src, Name string }

// MediaRefs lists a body's media blocks in document order, which is the
// order Markdown writes their ![name](attachment) placeholders in.
func MediaRefs(body string) []MediaRef {
	var root node
	if json.Unmarshal([]byte(body), &root) != nil {
		return nil
	}
	var out []MediaRef
	var walk func(n node)
	walk = func(n node) {
		if n.Type == "media" {
			src, _ := n.Attrs["src"].(string)
			name, _ := n.Attrs["name"].(string)
			out = append(out, MediaRef{Src: src, Name: name})
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(root)
	return out
}

// CreateWithBody creates an imported note from a ready body (DocFromMarkdown).
func (s *Service) CreateWithBody(ctx context.Context, title, body, folder string) (Note, error) {
	return s.insertAs(ctx, title, body, folder, "", true)
}
