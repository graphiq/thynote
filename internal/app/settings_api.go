package app

import (
	"context"
	"encoding/json"
	"time"

	"thynote/internal/llm"
	"thynote/internal/llm/ollama"
	"thynote/internal/providers"
	"thynote/internal/settings"
)

type SettingsAPI struct{ a *App }

func (s *SettingsAPI) Get() (settings.Settings, error) { return s.a.settings.Load(s.a.ctx) }

// Save applies settings immediately: embedder swap, metrics, date format.
func (s *SettingsAPI) Save(next settings.Settings) (settings.Settings, error) {
	a := s.a
	prev, _ := a.settings.Load(a.ctx)
	url, err := ollama.NormalizeURL(next.OllamaURL)
	if err != nil {
		return prev, &userError{err.Error()}
	}
	next.OllamaURL = url
	saved, err := a.settings.Save(a.ctx, next)
	if err != nil {
		return saved, err
	}
	a.rec.SetEnabled(saved.LocalMetrics)
	a.tasks.SetDayFirst(saved.DayFirstDates)
	a.vault.CloseAfter(minutes(saved.VaultMinutes))
	if prev.EmbedProvider != saved.EmbedProvider || prev.EmbedModel != saved.EmbedModel || prev.OllamaURL != saved.OllamaURL {
		a.setEmbedding(saved)
		go a.indexer.Reload(a.ctx)
	}
	return saved, nil
}

// ProviderInfo is a profile plus whether it's ready to use.
type ProviderInfo struct {
	llm.Profile
	HasKey   bool `json:"hasKey"`   // ready to use: has a key, or needs none
	KeySaved bool `json:"keySaved"` // a key is stored (optional for Ollama: a remote server's)
}

func (s *SettingsAPI) Providers() ([]ProviderInfo, error) {
	cfg, _ := s.a.settings.Load(s.a.ctx)
	var out []ProviderInfo
	for _, p := range providers.Profiles(cfg) {
		key, _ := s.a.secrets.Get(p.ID)
		out = append(out, ProviderInfo{Profile: p, HasKey: !p.NeedsKey || key != "", KeySaved: key != ""})
	}
	return out, nil
}

// Models lists what a provider offers, which doubles as a connection test.
func (s *SettingsAPI) Models(providerID string) ([]string, error) {
	cfg, _ := s.a.settings.Load(s.a.ctx)
	p, err := providers.New(providerID, cfg, s.a.secrets)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(s.a.ctx, 8*time.Second)
	defer cancel()
	models, err := p.Models(ctx)
	if err != nil {
		e := llm.AsError(providerID, err)
		return nil, &userError{e.Hint()}
	}
	return models, nil
}

// SetKey stores an API key in the OS credential store. Empty removes it.
func (s *SettingsAPI) SetKey(providerID, key string) error {
	if err := s.a.secrets.Set(providerID, key); err != nil {
		return err
	}
	cfg, _ := s.a.settings.Load(s.a.ctx)
	if cfg.EmbedProvider == providerID {
		s.a.setEmbedding(cfg)
		go s.a.indexer.Reload(s.a.ctx)
	}
	return nil
}

type userError struct{ msg string }

func (e *userError) Error() string { return e.msg }

func mustJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}
