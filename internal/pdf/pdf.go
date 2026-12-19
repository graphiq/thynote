// Package pdf turns a self-contained HTML page into a PDF, with no print
// window: text stays text, and fonts, formulas and right-to-left lines come
// out as the app draws them, because the same engine lays them out.
//
// The work happens in a second, invisible copy of thynote (Command), for two
// reasons. The WebView2 library ends its process on any error, which must
// never be the one holding the user's unsaved typing. And the page goes to it
// through a pipe, so a locked note's text isn't left in a temporary file.
package pdf

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Command is the argument that makes thynote run Worker instead of the app.
const Command = "pdf-worker"

const (
	timeout       = 60 * time.Second
	profilePrefix = "thynote-pdf-"
)

// Render returns html as a PDF. Page size and margins are the page's own
// (CSS @page).
func Render(ctx context.Context, html []byte) ([]byte, error) {
	if !Supported() {
		return nil, errors.New("PDF export isn't available on this system")
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	removeProfiles(time.Hour) // left by an export that was cut short
	profile, err := os.MkdirTemp("", profilePrefix)
	if err != nil {
		return nil, err
	}
	defer removeSoon(profile)

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, Command, profile)
	var out, problems bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(html), &out, &problems
	hideWindow(cmd)
	err = cmd.Run()
	switch {
	case ctx.Err() != nil:
		return nil, errors.New("making the PDF took too long")
	case err != nil:
		lines := strings.Split(strings.TrimSpace(problems.String()), "\n")
		return nil, errors.New("couldn't make the PDF: " + strings.TrimSpace(lines[len(lines)-1]))
	case !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")):
		return nil, errors.New("couldn't make the PDF")
	}
	return out.Bytes(), nil
}

// removeSoon deletes the engine's working folder, which it may hold on to
// for a moment after it ends.
func removeSoon(dir string) {
	go func() {
		for range 20 {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
	}()
}

func removeProfiles(olderThan time.Duration) {
	dirs, _ := filepath.Glob(filepath.Join(os.TempDir(), profilePrefix+"*"))
	for _, d := range dirs {
		if fi, err := os.Stat(d); err == nil && time.Since(fi.ModTime()) > olderThan {
			os.RemoveAll(d)
		}
	}
}
