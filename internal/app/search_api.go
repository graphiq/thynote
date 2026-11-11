package app

import (
	"thynote/internal/search"
)

type SearchAPI struct{ a *App }

func (s *SearchAPI) Search(query string, limit int) ([]search.Hit, error) {
	return s.a.search.Search(s.a.ctx, query, limit)
}

func (s *SearchAPI) Status() search.IndexStatus { return s.a.indexer.Status() }
