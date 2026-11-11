package search

import (
	"crypto/sha1"
	"encoding/hex"
	"strings"
	"unicode/utf8"
)

const chunkTarget = 700 // characters; roughly 150–200 tokens

type chunk struct {
	text string
	hash string
}

// chunkNote splits a note into paragraph-aligned chunks. Each chunk is
// prefixed with the title so a chunk alone still carries its topic.
func chunkNote(title, plain string) []chunk {
	plain = strings.TrimSpace(plain)
	if plain == "" && strings.TrimSpace(title) == "" {
		return nil
	}
	prefix := ""
	if title != "" {
		prefix = title + "\n"
	}
	var out []chunk
	var cur strings.Builder
	emit := func() {
		if t := strings.TrimSpace(cur.String()); t != "" || len(out) == 0 {
			text := prefix + t
			sum := sha1.Sum([]byte(text))
			out = append(out, chunk{text: text, hash: hex.EncodeToString(sum[:])})
		}
		cur.Reset()
	}
	for _, para := range strings.Split(plain, "\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		if cur.Len() > 0 && cur.Len()+len(para) > chunkTarget {
			emit()
		}
		for len(para) > chunkTarget*2 { // a single giant paragraph
			cut := strings.LastIndex(para[:chunkTarget], " ")
			if cut <= 0 {
				cut = chunkTarget
				for cut > 0 && !utf8.RuneStart(para[cut]) {
					cut-- // never split a multi-byte character
				}
			}
			cur.WriteString(para[:cut])
			emit()
			para = strings.TrimSpace(para[cut:])
		}
		if cur.Len() > 0 {
			cur.WriteByte('\n')
		}
		cur.WriteString(para)
	}
	emit()
	return out
}
