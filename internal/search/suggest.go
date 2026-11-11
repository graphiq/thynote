package search

import (
	"context"
	"sort"
)

// Content-based filing: which folder is this note about? Each folder's
// "meaning" is the average of its notes' vectors; the note goes with the
// folder it's clearly closest to. Pure local arithmetic over the search
// index: no model call, no tokens, nothing leaves the device.

// FolderGuess is a confident suggestion, or nothing.
type FolderGuess struct {
	Folder string  `json:"folder"`
	Score  float64 `json:"score"`
}

const (
	minFolderNotes = 2    // a folder needs a few notes before its meaning is reliable
	minNoteText    = 60   // characters; a title alone isn't enough to go on
	minGuessScore  = 0.55 // cosine similarity to the folder's centroid
	minMargin      = 0.03 // and clearly ahead of the runner-up
)

// SuggestFolder returns the folder a note most clearly belongs in, or nil
// when nothing is a confident match (or the note isn't indexed yet).
func (s *Service) SuggestFolder(ctx context.Context, noteID string) (*FolderGuess, error) {
	own, textLen := s.vectors.noteVector(noteID)
	if own == nil || textLen < minNoteText {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT n.id, f.name FROM notes n JOIN folders f ON f.id = n.folder_id
		 WHERE n.deleted_at IS NULL AND n.id != ?`, noteID)
	if err != nil {
		return nil, err
	}
	type acc struct {
		sum   []float32
		count int
	}
	folders := map[string]*acc{}
	// The single most similar filed note acts as a veto: if it lives
	// somewhere else (say a new folder with one note), stay quiet rather
	// than push the note into the nearest big folder.
	nearestFolder, nearestScore := "", float32(-1)
	for rows.Next() {
		var id, folder string
		if err := rows.Scan(&id, &folder); err != nil {
			rows.Close()
			return nil, err
		}
		v, _ := s.vectors.noteVector(id)
		if v == nil {
			continue
		}
		if sc := dot(own, v); sc > nearestScore {
			nearestFolder, nearestScore = folder, sc
		}
		a := folders[folder]
		if a == nil {
			a = &acc{sum: make([]float32, len(v))}
			folders[folder] = a
		}
		if len(v) != len(a.sum) {
			continue
		}
		for i := range v {
			a.sum[i] += v[i]
		}
		a.count++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var ranked []FolderGuess
	for name, a := range folders {
		if a.count < minFolderNotes {
			continue
		}
		normalize(a.sum)
		ranked = append(ranked, FolderGuess{Folder: name, Score: float64(dot(own, a.sum))})
	}
	if len(ranked) == 0 {
		return nil, nil
	}
	sort.Slice(ranked, func(i, j int) bool { return ranked[i].Score > ranked[j].Score })
	best := ranked[0]
	if best.Score < minGuessScore || (len(ranked) > 1 && best.Score-ranked[1].Score < minMargin) || nearestFolder != best.Folder {
		return nil, nil
	}
	return &best, nil
}

// noteVector is the normalised mean of a note's chunk vectors, plus how
// much text they cover. nil when the note isn't indexed.
func (v *vectorIndex) noteVector(id string) ([]float32, int) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	chunks := v.byNote[id]
	if len(chunks) == 0 {
		return nil, 0
	}
	mean := make([]float32, len(chunks[0].vec))
	text := 0
	for _, c := range chunks {
		if len(c.vec) != len(mean) {
			continue
		}
		for i := range c.vec {
			mean[i] += c.vec[i]
		}
		text += len(c.text)
	}
	normalize(mean)
	return mean, text
}
