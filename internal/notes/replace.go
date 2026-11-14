package notes

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Edits the assistant makes to a note's content. They all keep the note
// (id, folder, links, history) and touch as little of it as they can.

var (
	// ErrTouchesMedia: the text to change runs through an image or an
	// @mention, which a text edit would lose.
	ErrTouchesMedia = errors.New("that text runs through an image or an @mention, which this edit would lose")
	// ErrComplexBlock: the text sits in formatting an edit can't rebuild
	// exactly (a nested list, a quote over several lines).
	ErrComplexBlock = errors.New("that text is inside formatting this edit can't keep (a nested list or a multi-line quote)")
)

// ReplaceText swaps find for repl in a note, keeping everything else as it
// was. Markdown in repl becomes real formatting. It tries, in order:
//
//  1. inside one run of text (keeps that text's own marks exactly), for a
//     one-line repl;
//  2. in the note's Markdown (the text read_note shows), so find may cross
//     formatting ("uses `void*` for") and paragraphs; only the blocks the
//     match touches are rebuilt;
//
// first exactly, then loosely (ignoring case, spacing and Markdown markers,
// so text copied without its ** or ` still matches). all replaces every
// match; otherwise only the first. Returns how many matches changed; 0 with
// a nil error means find isn't in the note.
func (s *Service) ReplaceText(ctx context.Context, id, find, repl string, all bool) (int, error) {
	if strings.TrimSpace(find) == "" {
		return 0, nil
	}
	n, err := s.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	var doc node
	if err := json.Unmarshal([]byte(n.Body), &doc); err != nil {
		return 0, err
	}
	content, count, err := replaceDoc(doc.Content, find, repl, all)
	if count == 0 {
		return 0, err
	}
	doc.Content = content
	body, err := json.Marshal(doc)
	if err != nil {
		return 0, err
	}
	_, err = s.Save(ctx, id, n.Title, string(body))
	return count, err
}

func replaceDoc(blocks []node, find, repl string, all bool) ([]node, int, error) {
	inlineOK := !strings.Contains(repl, "\n") && !isBlockMarkdown(repl)
	var firstErr error
	for _, loose := range []bool{false, true} {
		if inlineOK {
			count := 0
			out := replaceInline(blocks, find, repl, loose, all, &count)
			if count > 0 {
				return out, count, nil
			}
		}
		out, count, err := replaceMarkdown(blocks, find, repl, all, loose)
		if count > 0 {
			return out, count, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return nil, 0, firstErr
}

// replaceMarkdown matches find in the Markdown of the whole note and
// rebuilds only the blocks the matches touch.
func replaceMarkdown(blocks []node, find, repl string, all, loose bool) ([]node, int, error) {
	mds := make([]string, len(blocks))
	starts := make([]int, len(blocks))
	var joined strings.Builder
	for i, b := range blocks {
		if i > 0 {
			joined.WriteString("\n\n")
		}
		starts[i] = joined.Len()
		mds[i] = blockMD(b)
		joined.WriteString(mds[i])
	}
	text := joined.String()
	spans := findSpans(text, find, loose, all)
	if len(spans) == 0 {
		return nil, 0, nil
	}
	blockAt := func(pos int) int {
		k := 0
		for i := range blocks {
			if starts[i] <= pos {
				k = i
			}
		}
		return k
	}
	first, last := blockAt(spans[0][0]), blockAt(max(spans[len(spans)-1][1]-1, spans[len(spans)-1][0]))
	for i := first; i <= last; i++ {
		if hasOpaque(blocks[i]) {
			return nil, 0, ErrTouchesMedia
		}
		if !roundTrips(blocks[i]) {
			return nil, 0, ErrComplexBlock
		}
	}
	segStart, segEnd := starts[first], starts[last]+len(mds[last])
	var seg strings.Builder
	pos := segStart
	for _, sp := range spans {
		seg.WriteString(text[pos:sp[0]])
		seg.WriteString(repl)
		pos = sp[1]
	}
	seg.WriteString(text[pos:segEnd])

	out := append([]node{}, blocks[:first]...)
	out = append(out, blocksFromText(seg.String())...)
	out = append(out, blocks[last+1:]...)
	return out, len(spans), nil
}

// findSpans finds find in text: byte ranges of the first match, or of every
// match with all. Loose matching ignores case, runs of whitespace,
// typographic quotes and Markdown markers (* _ ~ ` #); a loose match is
// widened over markers at its edges when that keeps them paired, so
// "`void*` for" is replaced whole rather than leaving a stray backtick.
func findSpans(text, find string, loose, all bool) [][2]int {
	if !loose {
		var spans [][2]int
		for off := 0; ; {
			i := strings.Index(text[off:], find)
			if i < 0 {
				break
			}
			spans = append(spans, [2]int{off + i, off + i + len(find)})
			off += i + len(find)
			if !all {
				break
			}
		}
		return spans
	}
	norm, from, to := normalize(text)
	nf, _, _ := normalize(find)
	nf = []rune(strings.TrimSpace(string(nf)))
	if len(nf) == 0 {
		return nil
	}
	needle := string(nf)
	var spans [][2]int
	for k := 0; k < len(norm); {
		sub := string(norm[k:])
		i := strings.Index(sub, needle)
		if i < 0 {
			break
		}
		r0 := k + utf8.RuneCountInString(sub[:i])
		r1 := r0 + len(nf) - 1
		spans = append(spans, widen(text, from[r0], to[r1]))
		k = r1 + 1
		if !all {
			break
		}
	}
	return spans
}

const markers = "*_~`#"

// normalize lowers text and drops what loose matching ignores, keeping for
// each kept rune the byte range it came from.
func normalize(s string) (out []rune, from, to []int) {
	space := false
	for i, r := range s {
		size := utf8.RuneLen(r)
		switch {
		case strings.ContainsRune(markers, r):
			continue
		case unicode.IsSpace(r):
			if space {
				to[len(to)-1] = i + size
				continue
			}
			space = true
			out, from, to = append(out, ' '), append(from, i), append(to, i+size)
			continue
		}
		space = false
		switch r {
		case '‘', '’':
			r = '\''
		case '“', '”':
			r = '"'
		}
		out, from, to = append(out, unicode.ToLower(r)), append(from, i), append(to, i+size)
	}
	return out, from, to
}

// widen grows [s, e) over Markdown markers at both edges, if the result
// has its markers paired; otherwise it keeps the original range.
func widen(text string, s, e int) [2]int {
	ws, we := s, e
	for ws > 0 && strings.IndexByte(markers, text[ws-1]) >= 0 && text[ws-1] != '#' {
		ws--
	}
	for we < len(text) && strings.IndexByte(markers, text[we]) >= 0 && text[we] != '#' {
		we++
	}
	if paired(text[ws:we]) {
		return [2]int{ws, we}
	}
	return [2]int{s, e}
}

func paired(s string) bool {
	return strings.Count(s, "`")%2 == 0 && strings.Count(s, "**")%2 == 0 && strings.Count(s, "~~")%2 == 0
}

// Rewrite replaces a note's whole content with Markdown text, in place
// (same note, folder and links); title "" keeps the title. Images and
// @mentions from the old content come back where the text still has their
// "![name](attachment)" and "@Title" (what Markdown shows for them).
func (s *Service) Rewrite(ctx context.Context, id, title, text string) error {
	n, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	var old node
	if strings.TrimSpace(n.Body) != "" {
		if err := json.Unmarshal([]byte(n.Body), &old); err != nil {
			return err
		}
	}
	media := map[string][]node{}
	mentions := map[string]node{}
	var collect func(node)
	collect = func(x node) {
		switch x.Type {
		case "media":
			name, _ := x.Attrs["name"].(string)
			media[mediaMD(name)] = append(media[mediaMD(name)], x)
		case "mention":
			if label, _ := x.Attrs["label"].(string); label != "" {
				mentions["@"+label] = x
			}
		}
		for _, c := range x.Content {
			collect(c)
		}
	}
	collect(old)

	blocks := blocksFromText(text)
	for i, b := range blocks {
		if b.Type == "paragraph" {
			key := strings.TrimSpace(inlineMD(b.Content))
			if list := media[key]; len(list) > 0 {
				blocks[i], media[key] = list[0], list[1:]
				continue
			}
		}
		if len(mentions) > 0 {
			blocks[i] = restoreMentions(b, mentions)
		}
	}
	if strings.TrimSpace(title) == "" {
		title = n.Title
	}
	body, err := json.Marshal(node{Type: "doc", Content: blocks})
	if err != nil {
		return err
	}
	_, err = s.Save(ctx, id, title, string(body))
	return err
}

// restoreMentions turns "@Title" text back into the mention nodes it was.
func restoreMentions(n node, mentions map[string]node) node {
	if n.Type == "codeBlock" {
		return n
	}
	var out []node
	for _, c := range n.Content {
		if c.Type != "text" || !strings.Contains(c.Text, "@") || hasMark(c, "code") {
			out = append(out, restoreMentions(c, mentions))
			continue
		}
		rest := c.Text
		for rest != "" {
			at, key := -1, ""
			for k := range mentions {
				if i := strings.Index(rest, k); i >= 0 && (at < 0 || i < at || (i == at && len(k) > len(key))) {
					at, key = i, k
				}
			}
			if at < 0 {
				out = append(out, node{Type: "text", Text: rest, Marks: c.Marks})
				break
			}
			if at > 0 {
				out = append(out, node{Type: "text", Text: rest[:at], Marks: c.Marks})
			}
			out = append(out, mentions[key])
			rest = rest[at+len(key):]
		}
	}
	n.Content = out
	return n
}

func hasMark(n node, t string) bool {
	for _, m := range n.Marks {
		if m.Type == t {
			return true
		}
	}
	return false
}

// Insert adds Markdown text to a note as new blocks: at the start, after
// the block containing after, or (neither) at the end.
func (s *Service) Insert(ctx context.Context, id, text, after string, atStart bool) error {
	n, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	doc := node{Type: "doc"}
	if strings.TrimSpace(n.Body) != "" {
		if err := json.Unmarshal([]byte(n.Body), &doc); err != nil {
			return err
		}
	}
	add := blocksFromText(text)
	at := len(doc.Content)
	switch {
	case atStart:
		at = 0
	case strings.TrimSpace(after) != "":
		at = -1
		for _, loose := range []bool{false, true} {
			for i, b := range doc.Content {
				if len(findSpans(blockMD(b), after, loose, false)) > 0 {
					at = i + 1
					break
				}
			}
			if at >= 0 {
				break
			}
		}
		if at < 0 {
			return ErrNotInNote
		}
	}
	content := append([]node{}, doc.Content[:at]...)
	content = append(content, add...)
	doc.Content = append(content, doc.Content[at:]...)
	body, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	_, err = s.Save(ctx, id, n.Title, string(body))
	return err
}

// ErrNotInNote: the text an insert should follow isn't in the note.
var ErrNotInNote = errors.New("that text isn't in the note")

// Append adds markdown text at the end of a note as new blocks.
func (s *Service) Append(ctx context.Context, id, text string) error {
	return s.Insert(ctx, id, text, "", false)
}

func isBlockMarkdown(s string) bool {
	t := strings.TrimSpace(s)
	return strings.HasPrefix(t, "#") || strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") ||
		strings.HasPrefix(t, "> ") || strings.HasPrefix(t, "```") || numbered.MatchString(t)
}

// replaceInline replaces within text nodes, splicing in repl's formatted
// nodes; they keep the marks of the text they replace. With fold, case is
// ignored.
func replaceInline(nodes []node, find, repl string, fold, all bool, count *int) []node {
	var out []node
	for _, nd := range nodes {
		if nd.Type == "text" && (*count == 0 || all) {
			if i := index(nd.Text, find, fold); i >= 0 {
				rest := nd.Text
				for i >= 0 {
					if i > 0 {
						out = append(out, node{Type: "text", Text: rest[:i], Marks: nd.Marks})
					}
					out = append(out, inline(repl, nd.Marks)...)
					*count++
					rest = rest[i+len(find):]
					i = -1
					if all {
						i = index(rest, find, fold)
					}
				}
				if rest != "" {
					out = append(out, node{Type: "text", Text: rest, Marks: nd.Marks})
				}
				continue
			}
		}
		if len(nd.Content) > 0 {
			nd.Content = replaceInline(nd.Content, find, repl, fold, all, count)
		}
		out = append(out, nd)
	}
	return mergeText(out)
}

func hasOpaque(n node) bool {
	if n.Type == "media" || n.Type == "mention" {
		return true
	}
	for _, c := range n.Content {
		if hasOpaque(c) {
			return true
		}
	}
	return false
}

// index finds find in text; with fold, ignoring case (only where lowering
// keeps byte lengths, so positions stay valid).
func index(text, find string, fold bool) int {
	if !fold {
		return strings.Index(text, find)
	}
	lower, lfind := strings.ToLower(text), strings.ToLower(find)
	if len(lower) != len(text) || len(lfind) != len(find) {
		return -1
	}
	return strings.Index(lower, lfind)
}
