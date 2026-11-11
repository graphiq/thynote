package notes

import (
	"context"
	"encoding/json"
	"strings"
)

// SetTaskChecked ticks or unticks the first checkbox whose line matches.
// Lines are given as plain text does ("[ ] buy milk"). The document is
// edited as generic JSON so every other attribute survives untouched.
// It reports whether a checkbox was found.
func SetTaskChecked(body string, match func(line string) bool, checked bool) (string, bool) {
	var doc map[string]any
	if json.Unmarshal([]byte(body), &doc) != nil {
		return body, false
	}
	if !setChecked(doc, match, checked) {
		return body, false
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return body, false
	}
	return string(out), true
}

func setChecked(n map[string]any, match func(string) bool, checked bool) bool {
	if n["type"] == "taskItem" {
		attrs, _ := n["attrs"].(map[string]any)
		was, _ := attrs["checked"].(bool)
		prefix := "[ ] "
		if was {
			prefix = "[x] "
		}
		if match(prefix + itemText(n)) {
			if attrs == nil {
				attrs = map[string]any{}
				n["attrs"] = attrs
			}
			attrs["checked"] = checked
			return true
		}
	}
	kids, _ := n["content"].([]any)
	for _, k := range kids {
		if child, ok := k.(map[string]any); ok && setChecked(child, match, checked) {
			return true
		}
	}
	return false
}

// itemText is the text of a task item's own paragraph (not nested lists).
func itemText(item map[string]any) string {
	kids, _ := item["content"].([]any)
	for _, k := range kids {
		if p, ok := k.(map[string]any); ok && p["type"] == "paragraph" {
			var b strings.Builder
			collect(p, &b)
			return strings.TrimSpace(b.String())
		}
	}
	return ""
}

func collect(n map[string]any, b *strings.Builder) {
	if t, ok := n["text"].(string); ok {
		b.WriteString(t)
	}
	if n["type"] == "hardBreak" {
		b.WriteByte(' ')
	}
	kids, _ := n["content"].([]any)
	for _, k := range kids {
		if child, ok := k.(map[string]any); ok {
			collect(child, b)
		}
	}
}

// SetChecked updates a checkbox in a stored note (see SetTaskChecked).
// Saving goes through Save, so search, tasks and the UI all follow.
func (s *Service) SetChecked(ctx context.Context, id string, match func(line string) bool, checked bool) (bool, error) {
	n, err := s.Get(ctx, id)
	if err != nil {
		return false, err
	}
	body, found := SetTaskChecked(n.Body, match, checked)
	if !found {
		return false, nil
	}
	_, err = s.Save(ctx, id, n.Title, body)
	return err == nil, err
}
