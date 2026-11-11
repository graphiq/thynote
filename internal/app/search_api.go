package app

import (
	"thynote/internal/search"
)

type SearchAPI struct{ a *App }

func (s *SearchAPI) Search(query string, limit int) ([]search.Hit, error) {
	return s.a.search.Search(s.a.ctx, query, limit)
}

func (s *SearchAPI) Status() search.IndexStatus { return s.a.indexer.Status() }

// Warm loads the embedding model in the background, so the search that
// follows (the finder just opened) can match by meaning straight away.
func (s *SearchAPI) Warm() { s.a.search.Warm() }
