package transfer

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"thynote/internal/media"
	"thynote/internal/notes"
)

// ---------- export ----------

// Exported says what an export wrote.
type Exported struct {
	Dir   string `json:"dir"`
	Notes int    `json:"notes"`
	Files int    `json:"files"`
	// Locked notes are left out: an export is readable by anyone.
	Locked int `json:"locked"`
}

var placeholder = regexp.MustCompile(`!\[([^\]]*)\]\(attachment\)`)

// ExportMarkdown writes every live note as a .md file under a new folder in
// parent, mirroring thynote's folders. Files the notes show are copied into
// attachments/ and linked relatively, so the export opens as-is in other
// Markdown apps (Obsidian, VS Code, GitHub).
func ExportMarkdown(ctx context.Context, ns *notes.Service, store *media.Store, parent string) (Exported, error) {
	root := uniqueDir(filepath.Join(parent, "thynote export "+time.Now().Format("2006-01-02")))
	res := Exported{Dir: root}
	ids, err := ns.AllIDs(ctx)
	if err != nil {
		return res, err
	}
	if res.Locked, err = ns.LockedCount(ctx); err != nil {
		return res, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return res, err
	}
	copied := map[string]bool{}
	used := map[string]bool{} // file paths taken, case-insensitively
	for _, id := range ids {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		n, err := ns.Get(ctx, id)
		if err != nil {
			continue
		}
		var segs []string
		if n.Folder != "" {
			for _, s := range strings.Split(n.Folder, "/") {
				segs = append(segs, safeName(s))
			}
		}
		dir := filepath.Join(append([]string{root}, segs...)...)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return res, err
		}
		file := uniqueFile(filepath.Join(dir, FileName(n.Title)), used)

		up := strings.Repeat("../", len(segs))
		md := linkedMarkdown(n.Body, func(ref notes.MediaRef) (string, bool) {
			src, ok := store.Path(ref.Src)
			if !ok {
				return "", false
			}
			name := filepath.Base(src)
			if !copied[name] {
				if err := copyFile(src, filepath.Join(root, "attachments", name)); err != nil {
					return "", false
				}
				copied[name] = true
				res.Files++
			}
			return up + "attachments/" + name, true
		})
		if err := os.WriteFile(file, []byte(md+"\n"), 0o644); err != nil {
			return res, err
		}
		res.Notes++
	}
	return res, nil
}

// linkedMarkdown is a note's Markdown with each ![name](attachment) pointed at
// its file, in order. link puts a file in place and says where that is.
func linkedMarkdown(body string, link func(notes.MediaRef) (string, bool)) string {
	refs := notes.MediaRefs(body)
	k := 0
	return placeholder.ReplaceAllStringFunc(notes.Markdown(body), func(m string) string {
		if k >= len(refs) {
			return m
		}
		ref := refs[k]
		k++
		target, ok := link(ref)
		if !ok {
			return m
		}
		alt := ref.Name
		if alt == "" {
			alt = path.Base(target)
		}
		return "![" + alt + "](" + target + ")"
	})
}

// ExportNote writes one note as Markdown to file. Files it shows, read with
// open, go into attachments/ beside it.
func ExportNote(n notes.Note, file string, open func(src string) (io.ReadCloser, error)) error {
	var failed error
	md := linkedMarkdown(n.Body, func(ref notes.MediaRef) (string, bool) {
		in, err := open(ref.Src)
		if err != nil {
			return "", false // gone already: the note shows it as missing too
		}
		defer in.Close()
		target := "attachments/" + path.Base(ref.Src)
		dst := filepath.Join(filepath.Dir(file), filepath.FromSlash(target))
		if _, err := os.Stat(dst); err == nil {
			return target, true // names are unique to their content
		}
		b, err := io.ReadAll(in)
		if err == nil {
			err = os.MkdirAll(filepath.Dir(dst), 0o755)
		}
		if err == nil {
			err = os.WriteFile(dst, b, 0o644)
		}
		if err != nil {
			failed = err
		}
		return target, err == nil
	})
	if failed != nil {
		return failed
	}
	return os.WriteFile(file, []byte(md+"\n"), 0o644)
}

// FileName suggests a file name for a note, without an extension.
func FileName(title string) string {
	if strings.TrimSpace(title) == "" {
		return "Untitled"
	}
	return safeName(title)
}

// safeName makes a title usable as a file or folder name on every OS.
func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '-'
		}
		return r
	}, strings.TrimSpace(s))
	s = strings.TrimRight(s, ". ")
	if len([]rune(s)) > 120 {
		s = string([]rune(s)[:120])
	}
	switch strings.ToUpper(s) {
	case "", "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "LPT1", "LPT2", "LPT3":
		return "_" + s
	}
	return s
}

func uniqueFile(base string, used map[string]bool) string {
	p := base + ".md"
	for i := 2; used[strings.ToLower(p)]; i++ {
		p = fmt.Sprintf("%s (%d).md", base, i)
	}
	used[strings.ToLower(p)] = true
	return p
}

func uniqueDir(p string) string {
	out := p
	for i := 2; ; i++ {
		if _, err := os.Stat(out); os.IsNotExist(err) {
			return out
		}
		out = fmt.Sprintf("%s (%d)", p, i)
	}
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

// ---------- import ----------

// Imported says what an import did.
type Imported struct {
	Folder  string `json:"folder"`
	Notes   int    `json:"notes"`
	Files   int    `json:"files"`
	Skipped int    `json:"skipped"`
}

const maxImportFile = 5 << 20 // a 5 MB text file is a log, not a note

var wikiEmbed = regexp.MustCompile(`(?m)^\s*!\[\[([^\]|]+)(?:\|[^\]]*)?\]\]\s*$`)

// ImportMarkdown reads every .md, .markdown and .txt file under dir into
// notes, in a top-level folder named after dir with the same subfolders.
// A file's first "# heading" becomes its title (else its file name), and
// images it shows from disk ("![](pic.png)", Obsidian's "![[pic.png]]")
// are stored like dropped files. Hidden folders (.obsidian, .git) are
// skipped. Nothing outside dir is read.
func ImportMarkdown(ctx context.Context, ns *notes.Service, store *media.Store, dir string) (Imported, error) {
	dir = filepath.Clean(dir)
	top := notes.CleanPath(safeName(filepath.Base(dir)))
	res := Imported{Folder: top}

	// Every file by base name, for embeds that name a file anywhere in the vault.
	byName := map[string]string{}
	var docs []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		byName[strings.ToLower(d.Name())] = p
		switch strings.ToLower(filepath.Ext(p)) {
		case ".md", ".markdown", ".txt":
			docs = append(docs, p)
		}
		return nil
	})
	if err != nil {
		return res, err
	}

	stored := map[string]notes.MediaAttrs{} // by path: a file shown twice is stored once
	for _, p := range docs {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		fi, err := os.Stat(p)
		if err != nil || fi.Size() > maxImportFile {
			res.Skipped++
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			res.Skipped++
			continue
		}
		text := strings.TrimPrefix(string(raw), string(rune(0xFEFF))) // a byte-order mark some editors write
		title, text := titleOf(text, strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)))
		text = wikiEmbed.ReplaceAllString(text, "![$1]($1)")

		rel, _ := filepath.Rel(dir, filepath.Dir(p))
		folder := top
		if rel != "." {
			folder = notes.CleanPath(top + "/" + filepath.ToSlash(rel))
		}
		base := filepath.Dir(p)
		body := notes.DocFromMarkdown(text, func(alt, target string) (notes.MediaAttrs, bool) {
			file, ok := resolve(dir, base, target, byName)
			if !ok {
				return notes.MediaAttrs{}, false
			}
			if a, ok := stored[file]; ok {
				return a, true
			}
			f, err := os.Open(file)
			if err != nil {
				return notes.MediaAttrs{}, false
			}
			defer f.Close()
			saved, err := store.Save(filepath.Base(file), f)
			if err != nil {
				return notes.MediaAttrs{}, false
			}
			a := notes.MediaAttrs{Src: saved.Src, Kind: saved.Kind, Name: saved.Name, Size: saved.Size}
			stored[file] = a
			res.Files++
			return a, true
		})
		if _, err := ns.CreateWithBody(ctx, title, body, folder); err != nil {
			return res, err
		}
		res.Notes++
	}
	return res, nil
}

// titleOf takes a leading "# Title" line as the title; otherwise the file name.
func titleOf(text, fallback string) (string, string) {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "# ") {
			return strings.TrimSpace(t[2:]), strings.Join(lines[i+1:], "\n")
		}
		break
	}
	return fallback, text
}

// resolve finds an image a note shows: relative to the note, else by name
// anywhere in the imported folder. Web links and paths leaving the folder
// are never followed.
func resolve(root, base, target string, byName map[string]string) (string, bool) {
	if strings.Contains(target, "://") || strings.HasPrefix(target, "data:") {
		return "", false
	}
	target = strings.ReplaceAll(target, "%20", " ")
	p := filepath.Clean(filepath.Join(base, filepath.FromSlash(target)))
	if inside(root, p) {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p, true
		}
	}
	if p, ok := byName[strings.ToLower(filepath.Base(target))]; ok && inside(root, p) {
		return p, true
	}
	return "", false
}

func inside(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
