package ollama

import (
	"strings"
	"testing"
)

func TestNormalizeURL(t *testing.T) {
	cases := map[string]string{
		"":                                "http://localhost:11434",
		"192.168.1.20":                    "http://192.168.1.20:11434",
		"  gaming-pc  ":                   "http://gaming-pc:11434",
		"gaming-pc:8080":                  "http://gaming-pc:8080",
		"http://192.168.1.20:11434/":      "http://192.168.1.20:11434",
		"https://ollama.example.com":      "https://ollama.example.com",
		"https://ollama.example.com/api/": "https://ollama.example.com",
		"https://example.com/ollama":      "https://example.com/ollama",
		"https://me:secret@example.com":   "https://example.com",
		"[fd7a:115c::1]":                  "http://[fd7a:115c::1]:11434",
		"localhost:11434":                 "http://localhost:11434",
	}
	for in, want := range cases {
		got, err := NormalizeURL(in)
		if err != nil || got != want {
			t.Errorf("%q: got %q %v, want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"ftp://x", "http://", "my pc"} {
		if got, err := NormalizeURL(bad); err == nil {
			t.Errorf("%q accepted as %q", bad, got)
		}
	}
}

func TestLocate(t *testing.T) {
	cases := map[string]Where{
		"http://localhost:11434":       ThisComputer,
		"http://127.0.0.1:11434":       ThisComputer,
		"http://[::1]:11434":           ThisComputer,
		"http://192.168.1.20:11434":    LocalNetwork,
		"http://10.0.0.5:11434":        LocalNetwork,
		"http://100.101.102.103:11434": LocalNetwork, // Tailscale
		"http://gaming-pc:11434":       LocalNetwork,
		"http://desk.local:11434":      LocalNetwork,
		"https://box.tail1234.ts.net":  LocalNetwork,
		"https://ollama.example.com":   Internet,
		"http://203.0.113.9:11434":     Internet,
	}
	for url, want := range cases {
		if got := Locate(url); got != want {
			t.Errorf("%s: %s, want %s", url, got, want)
		}
	}
	if !Encrypted("https://ollama.example.com") || !Encrypted("http://100.101.102.103:11434") || Encrypted("http://203.0.113.9:11434") {
		t.Error("Encrypted")
	}
}

func TestProfileSaysWhereTextGoes(t *testing.T) {
	if p := New("", "", false).Profile(); p.Where != "this-computer" || !strings.Contains(p.DataFlow, "stay on this device") {
		t.Errorf("%+v", p)
	}
	p := New("http://203.0.113.9:11434", "", false).Profile()
	if p.Where != "internet" || !strings.Contains(p.DataFlow, "203.0.113.9:11434") || !strings.Contains(p.DataFlow, "isn't encrypted") {
		t.Errorf("%+v", p)
	}
	for _, pro := range p.Pros {
		if strings.Contains(pro, "offline") {
			t.Error("a remote server doesn't work offline")
		}
	}
	if p := New("https://ollama.example.com", "", false).Profile(); !strings.Contains(p.DataFlow, "is encrypted") {
		t.Errorf("%+v", p.DataFlow)
	}
}

func TestTokenIsSent(t *testing.T) {
	p := New("https://x", "", false)
	if p.Headers() != nil {
		t.Fatal("headers without a key")
	}
	p.SetToken(" abc ")
	if p.Headers()["Authorization"] != "Bearer abc" {
		t.Fatal(p.Headers())
	}
}
