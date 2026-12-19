package pdf

import (
	"bytes"
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
)

// The test binary stands in for thynote.exe: Render starts it again as the worker.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == Command {
		os.Exit(Worker(os.Args[2]))
	}
	os.Exit(m.Run())
}

func TestRender(t *testing.T) {
	if !Supported() {
		t.Skip("no engine for it on this system")
	}
	page := `<!doctype html><html lang="en"><meta charset="utf-8"><title>Notes – مرحبا</title>
<style>@page { size: A4; margin: 20mm } h1 + p + h1 { break-before: page }</style>
<h1>One</h1><p>مرحبا</p><h1>Two</h1><img src="https://example.com/x.png">` + strings.Repeat("<!-- long -->", 300_000)
	got, err := Render(context.Background(), []byte(page))
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Skip("no WebView2 here:", err)
		}
		t.Fatal(err)
	}
	if !bytes.HasPrefix(got, []byte("%PDF-")) || !bytes.Contains(got, []byte("%%EOF")) {
		t.Fatalf("not a whole PDF: %d bytes", len(got))
	}
	if n := len(regexp.MustCompile(`/Type /Page\b[^s]`).FindAll(got, -1)); n != 2 {
		t.Errorf("%d pages, want 2", n)
	}
	// A4 is 595 x 842 points.
	if !regexp.MustCompile(`/MediaBox \[0 0 59[45]\S* 84[12]\S*\]`).Match(got) {
		t.Error("the page isn't A4")
	}
	if out := os.Getenv("PDF_OUT"); out != "" {
		os.WriteFile(out, got, 0o644)
	}
}

func TestRenderStops(t *testing.T) {
	if !Supported() {
		t.Skip("no engine for it on this system")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Render(ctx, []byte("<p>x")); err == nil {
		t.Fatal("a cancelled export should say so")
	}
}
