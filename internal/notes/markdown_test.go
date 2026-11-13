package notes

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"thynote/internal/store"
)

func marksOf(n node) string {
	var m []string
	for _, x := range n.Marks {
		m = append(m, x.Type)
	}
	return strings.Join(m, "+")
}

// flat lists "text[marks]" for every text node, to compare easily.
func flat(nodes []node) string {
	var parts []string
	var walk func([]node)
	walk = func(ns []node) {
		for _, n := range ns {
			if n.Type == "text" {
				parts = append(parts, n.Text+"["+marksOf(n)+"]")
			}
			walk(n.Content)
		}
	}
	walk(nodes)
	return strings.Join(parts, " ")
}

func TestInlineMarkdown(t *testing.T) {
	cases := map[string]string{
		"**AI-Powered Notes:** it helps":    "AI-Powered Notes:[bold]  it helps[]",
		"a *quiet* word and snake_case_var": "a [] quiet[italic]  word and snake_case_var[]",
		"run `go test` now":                 "run [] go test[code]  now[]",
		"see [the docs](https://x.dev) ok":  "see [] the docs[link]  ok[]",
		"2 * 3 * 4 stays":                   "2 * 3 * 4 stays[]",
		"**bold with *italic* inside**":     "bold with [bold] italic[bold+italic]  inside[bold]",
	}
	for in, want := range cases {
		if got := flat(inline(in, nil)); got != want {
			t.Errorf("%q\n got  %s\n want %s", in, got, want)
		}
	}
}

func TestBlocksFromText(t *testing.T) {
	blocks := blocksFromText("# Why thynote\n\n1. **Fast:** offline\n2. Private\n\n> quote\n---\n```go\nfmt.Println()\n```")
	var types []string
	for _, b := range blocks {
		types = append(types, b.Type)
	}
	if got := strings.Join(types, ","); got != "heading,paragraph,orderedList,paragraph,blockquote,horizontalRule,codeBlock" {
		t.Fatalf("blocks: %s", got)
	}
	if got := flat(blocks[2].Content); got != "Fast:[bold]  offline[] Private[]" {
		t.Fatalf("list: %s", got)
	}
}

func svc(t *testing.T) *Service {
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return NewService(db)
}

// Appending must keep what the note already had (it used to rebuild the
// note from plain text, dropping formatting and images).
func TestAppendKeepsExistingFormatting(t *testing.T) {
	s, ctx := svc(t), context.Background()
	n, _ := s.CreateFromText(ctx, "Plan", "**keep me bold**", "")
	if err := s.Append(ctx, n.ID, "- new item"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(ctx, n.ID)
	var doc node
	json.Unmarshal([]byte(got.Body), &doc)
	if f := flat(doc.Content); f != "keep me bold[bold] new item[]" {
		t.Fatalf("%s", f)
	}
}

func TestReplaceWithMarkdown(t *testing.T) {
	s, ctx := svc(t), context.Background()
	n, _ := s.CreateFromText(ctx, "Pitch", "thynote is good.\nsecond line", "")

	// One line: formatted in place.
	if k, err := s.ReplaceText(ctx, n.ID, "good", "**really** good", false); k != 1 || err != nil {
		t.Fatal(k, err)
	}
	got, _ := s.Get(ctx, n.ID)
	var doc node
	json.Unmarshal([]byte(got.Body), &doc)
	if f := flat(doc.Content); f != "thynote is [] really[bold]  good.[] second line[]" {
		t.Fatalf("inline: %s", f)
	}

	// Several lines: that block becomes a heading and a numbered list.
	if k, _ := s.ReplaceText(ctx, n.ID, "second line", "## Why\n1. **Fast**\n2. Private", false); k != 1 {
		t.Fatal("block replace didn't apply")
	}
	got, _ = s.Get(ctx, n.ID)
	json.Unmarshal([]byte(got.Body), &doc)
	var types []string
	for _, b := range doc.Content {
		types = append(types, b.Type)
	}
	if strings.Join(types, ",") != "paragraph,heading,orderedList" || !strings.Contains(got.Plain, "Private") {
		t.Fatalf("blocks %v / %q", types, got.Plain)
	}
}
