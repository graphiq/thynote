package media

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var refPattern = regexp.MustCompile(`/media/([0-9a-f]{64}(?:\.[a-z0-9]{1,10})?)`)

// Refs lists the stored files a note body points at.
func Refs(body string) []string {
	var out []string
	for _, m := range refPattern.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return out
}

// ReplaceRefs rewrites each /media/ address in a note body.
func ReplaceRefs(body string, fn func(ref string) string) string {
	return refPattern.ReplaceAllStringFunc(body, fn)
}

type SweepResult struct {
	Files int
	Bytes int64
}

// Sweep deletes stored files that nothing references, plus uploads that
// never finished (a crash mid-upload). Anything modified within grace is
// kept, so a file dropped moments ago, before its note was saved, is safe.
func (s *Store) Sweep(referenced map[string]bool, grace time.Duration) (SweepResult, error) {
	var res SweepResult
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return res, err
	}
	cutoff := time.Now().Add(-grace)
	for _, e := range entries {
		name := e.Name()
		stale := strings.HasPrefix(name, "upload-") || (validName.MatchString(name) && !referenced[name])
		if e.IsDir() || !stale {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		if os.Remove(filepath.Join(s.dir, name)) == nil {
			res.Files++
			res.Bytes += info.Size()
		}
	}
	return res, nil
}
