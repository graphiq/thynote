package notes

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// The note from the bug report: a paragraph with code-formatted words,
// a line, then a code block.
const dynArray = "A generic dynamic array in C uses `void*` for data storage and `memcpy` for copying.\n\nHere's an example:\n\n```c\n#include <stdio.h>\ntypedef struct { void *data; } Vector;\n```"

func TestMarkdownRoundTrips(t *testing.T) {
	in := "# Title\n\nSome **bold**, *italic*, ~~gone~~, `code` and [a link](https://x.dev).\n\n1. one\n2. two\n\n- [ ] todo\n- [x] done\n\n> quoted\n\n---\n\n```go\nfmt.Println(\"hi\")\n  indented\n```"
	doc := DocFromText(in)
	if got := Markdown(doc); got != in {
		t.Fatalf("round trip:\n got  %q\n want %q", got, in)
	}
	var root node
	json.Unmarshal([]byte(doc), &root)
	for _, b := range root.Content {
		if !roundTrips(b) {
			t.Errorf("%s doesn't round-trip: %q", b.Type, blockMD(b))
		}
	}
}

func TestReplaceAcrossFormattingAndBlocks(t *testing.T) {
	s, ctx := svc(t), context.Background()
	n, _ := s.CreateFromText(ctx, "Dynamic array", dynArray, "")

	// Plain words copied without the backticks still match, and the code
	// formatting they ran through is replaced whole (no stray backtick).
	if k, err := s.ReplaceText(ctx, n.ID, "uses void* for data storage and memcpy", "uses a struct and macros", false); k != 1 || err != nil {
		t.Fatal(k, err)
	}
	got, _ := s.Get(ctx, n.ID)
	md := Markdown(got.Body)
	if !strings.Contains(md, "C uses a struct and macros for copying.") || strings.Contains(md, "`") && !strings.Contains(md, "```c") {
		t.Fatalf("%q", md)
	}

	// A find spanning a paragraph and the code block.
	k, err := s.ReplaceText(ctx, n.ID, "Here's an example:\n```c\n#include <stdio.h>", "Example:\n\n```c\n#include <stdlib.h>", false)
	if k != 1 || err != nil {
		t.Fatal(k, err)
	}
	got, _ = s.Get(ctx, n.ID)
	md = Markdown(got.Body)
	if !strings.Contains(md, "Example:\n\n```c\n#include <stdlib.h>\ntypedef struct") {
		t.Fatalf("%q", md)
	}
}

func TestReplaceLooseIgnoresCaseSpacingAndQuotes(t *testing.T) {
	s, ctx := svc(t), context.Background()
	n, _ := s.CreateFromText(ctx, "Q", "It’s **really**   quite good.", "")
	if k, _ := s.ReplaceText(ctx, n.ID, "it's really quite", "It is very", false); k != 1 {
		t.Fatal("loose match failed")
	}
	got, _ := s.Get(ctx, n.ID)
	if Markdown(got.Body) != "It is very good." {
		t.Fatalf("%q", Markdown(got.Body))
	}
}

func TestReplaceRefusesToCrossMedia(t *testing.T) {
	s, ctx := svc(t), context.Background()
	n, _ := s.CreateFromText(ctx, "Pic", "before", "")
	body := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"before"}]},{"type":"media","attrs":{"name":"cat.png","src":"x"}},{"type":"paragraph","content":[{"type":"text","text":"after"}]}]}`
	s.Save(ctx, n.ID, "Pic", body)
	k, err := s.ReplaceText(ctx, n.ID, "before ![cat.png](attachment) after", "x", false)
	if k != 0 || err != ErrTouchesMedia {
		t.Fatal(k, err)
	}
	// Text next to it still edits fine.
	if k, _ := s.ReplaceText(ctx, n.ID, "after", "later", false); k != 1 {
		t.Fatal("simple edit failed")
	}
}

func TestRewriteKeepsMediaAndMentions(t *testing.T) {
	s, ctx := svc(t), context.Background()
	n, _ := s.CreateFromText(ctx, "Trip", "x", "")
	body := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"see "},{"type":"mention","attrs":{"id":"abc","label":"Packing"}}]},{"type":"media","attrs":{"name":"map.png","src":"m"}}]}`
	s.Save(ctx, n.ID, "Trip", body)
	md := Markdown(body)
	if md != "see @Packing\n\n![map.png](attachment)" {
		t.Fatalf("%q", md)
	}
	if err := s.Rewrite(ctx, n.ID, "", "# Plan\n\nCheck @Packing first.\n\n![map.png](attachment)\n\nDone."); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(ctx, n.ID)
	if got.Title != "Trip" || !strings.Contains(got.Body, `"type":"mention"`) || !strings.Contains(got.Body, `"src":"m"`) {
		t.Fatalf("%s / %s", got.Title, got.Body)
	}
	if Markdown(got.Body) != "# Plan\n\nCheck @Packing first.\n\n![map.png](attachment)\n\nDone." {
		t.Fatalf("%q", Markdown(got.Body))
	}
}

func TestInsertAtStartAndAfter(t *testing.T) {
	s, ctx := svc(t), context.Background()
	n, _ := s.CreateFromText(ctx, "L", "# Intro\n\nfirst\n\nlast", "")
	if err := s.Insert(ctx, n.ID, "middle", "First", false); err != nil {
		t.Fatal(err)
	}
	if err := s.Insert(ctx, n.ID, "**Summary:** short", "", true); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(ctx, n.ID)
	if md := Markdown(got.Body); md != "**Summary:** short\n\n# Intro\n\nfirst\n\nmiddle\n\nlast" {
		t.Fatalf("%q", md)
	}
	if err := s.Insert(ctx, n.ID, "x", "nowhere", false); err != ErrNotInNote {
		t.Fatal(err)
	}
}
