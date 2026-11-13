package notes

import (
	"context"
	"encoding/json"
	"strings"
)

// ReplaceText swaps find for repl inside a note's text, keeping everything
// else (formatting, images, links) as it was. Markdown in repl becomes real
// formatting. A one-line repl is spliced into the matching text, keeping
// that text's own marks; a multi-line or block repl ("1. …", "# …") rebuilds
// only the block it lands in. Exact case is tried first, then
// case-insensitive. all replaces every match; otherwise only the first.
// Returns how many matches changed.
func (s *Service) ReplaceText(ctx context.Context, id, find, repl string, all bool) (int, error) {
	if find == "" {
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
	blockMode := strings.Contains(repl, "\n") || isBlockMarkdown(repl)
	for _, fold := range []bool{false, true} {
		count := 0
		var content []node
		if blockMode {
			content = replaceBlocks(doc.Content, find, repl, fold, all, &count)
		} else {
			content = replaceInline(doc.Content, find, repl, fold, all, &count)
		}
		if count > 0 {
			doc.Content = content
			body, err := json.Marshal(doc)
			if err != nil {
				return 0, err
			}
			_, err = s.Save(ctx, id, n.Title, string(body))
			return count, err
		}
	}
	return 0, nil
}

// Append adds markdown text at the end of a note as new blocks. (It used
// to rebuild the whole note from plain text, losing its formatting.)
func (s *Service) Append(ctx context.Context, id, text string) error {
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
	doc.Content = append(doc.Content, blocksFromText(text)...)
	body, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	_, err = s.Save(ctx, id, n.Title, string(body))
	return err
}

func isBlockMarkdown(s string) bool {
	t := strings.TrimSpace(s)
	return strings.HasPrefix(t, "#") || strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") ||
		strings.HasPrefix(t, "> ") || strings.HasPrefix(t, "```") || numbered.MatchString(t)
}

// replaceInline replaces within text nodes, splicing in repl's formatted
// nodes; they keep the marks of the text they replace.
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

// replaceBlocks rebuilds each top-level block whose text contains find from
// its text with the replacement. Blocks holding media, @mentions or code are
// never rebuilt (that would lose them); they get an inline replacement.
func replaceBlocks(blocks []node, find, repl string, fold, all bool, count *int) []node {
	var out []node
	for _, b := range blocks {
		if *count > 0 && !all {
			out = append(out, b)
			continue
		}
		if b.Type == "codeBlock" || hasOpaque(b) {
			out = append(out, replaceInline([]node{b}, find, strings.ReplaceAll(repl, "\n", " "), fold, all, count)...)
			continue
		}
		var sb strings.Builder
		writeBlock(&sb, b)
		plain := strings.TrimRight(sb.String(), "\n")
		replaced, k := replaceIn(plain, find, repl, fold, all)
		if k == 0 {
			out = append(out, b)
			continue
		}
		*count += k
		out = append(out, blocksFromText(replaced)...)
	}
	return out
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

// replaceIn replaces in plain text (first match, or all).
func replaceIn(text, find, repl string, fold, all bool) (string, int) {
	var b strings.Builder
	count, rest := 0, text
	for {
		i := index(rest, find, fold)
		if i < 0 || (count > 0 && !all) {
			break
		}
		b.WriteString(rest[:i])
		b.WriteString(repl)
		rest = rest[i+len(find):]
		count++
	}
	b.WriteString(rest)
	return b.String(), count
}
