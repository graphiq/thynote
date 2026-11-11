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

// SuggestFolder offers a folder from what a note is about, if one is a
// confident match and the user has this on. Local vectors only.
func (s *SearchAPI) SuggestFolder(noteID string) (*search.FolderGuess, error) {
	if !s.a.config().SuggestFolders {
		return nil, nil
	}
	return s.a.search.SuggestFolder(s.a.ctx, noteID)
}
