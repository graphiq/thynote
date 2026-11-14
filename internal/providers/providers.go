// Package providers builds concrete llm providers from settings and keys.
// It is the only place that knows every provider exists.
package providers

import (
	"fmt"
	"strings"

	"thynote/internal/llm"
	"thynote/internal/llm/gemini"
	"thynote/internal/llm/ollama"
	"thynote/internal/llm/openaicompat"
	"thynote/internal/search"
	"thynote/internal/secrets"
	"thynote/internal/settings"
)

// IDs lists providers in the order the UI shows them: local first.
var IDs = []string{"ollama", "gemini", "groq"}

// New constructs one provider by id.
func New(id string, s settings.Settings, keys secrets.Store) (llm.Provider, error) {
	switch id {
	case "ollama":
		p := ollama.New(s.OllamaURL, s.KeepAlive, s.LocalThinking)
		p.SetContext(s.LocalContext)
		if key, err := keys.Get("ollama"); err == nil {
			p.SetToken(key) // only a remote server behind a proxy has one
		}
		return p, nil
	case "gemini":
		key, err := keys.Get("gemini")
		return gemini.New(key), err
	case "groq":
		key, err := keys.Get("groq")
		return openaicompat.NewGroq(key), err
	}
	return nil, fmt.Errorf("unknown provider %q", id)
}

// EmbedKeepAlive is how long Ollama keeps the embedding model after its
// last use.
const EmbedKeepAlive = "1h"

// Embedding returns the configured embedder, or a zero value when
// semantic search is off or the provider can't embed.
func Embedding(s settings.Settings, keys secrets.Store) search.Embedding {
	if s.EmbedProvider == "off" {
		return search.Embedding{}
	}
	if s.EmbedProvider == "ollama" {
		// The embedding model is small (~0.3 GB) and every search needs it.
		// Loading it cold takes seconds, longer than a search can wait, so
		// it stays loaded while thynote is in use: every search, index update
		// and finder open renews the hour, and exit unloads it. Not "forever":
		// if thynote crashes or is killed, an Ollama it didn't start would
		// hold the model until restarted; this way it lets go within the hour.
		s.KeepAlive = EmbedKeepAlive
	}
	p, err := New(s.EmbedProvider, s, keys)
	if err != nil {
		return search.Embedding{}
	}
	e, ok := p.(llm.Embedder)
	if !ok {
		return search.Embedding{}
	}
	model := s.EmbedModel
	if model == "" {
		model = p.Profile().EmbedModel
	}
	emb := search.Embedding{Embedder: e, Model: model, ID: s.EmbedProvider + "/" + model}
	if strings.HasPrefix(model, "nomic-embed") {
		emb.QueryPrefix, emb.DocPrefix = "search_query: ", "search_document: "
	}
	return emb
}

// Profiles describes every provider, for the settings screen.
func Profiles(s settings.Settings) []llm.Profile {
	out := make([]llm.Profile, 0, len(IDs))
	for _, id := range IDs {
		p, _ := New(id, s, secrets.Memory{})
		out = append(out, p.Profile())
	}
	return out
}
