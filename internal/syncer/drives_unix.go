//go:build !windows

package syncer

import (
	"os"
	"path/filepath"
)

// driveRoots lists where removable drives are mounted on macOS and Linux.
func driveRoots() []string {
	var out []string
	for _, pattern := range []string{"/Volumes/*", "/media/*/*", "/run/media/*/*", "/mnt/*"} {
		matches, _ := filepath.Glob(pattern)
		for _, m := range matches {
			if fi, err := os.Stat(m); err == nil && fi.IsDir() {
				out = append(out, m)
			}
		}
	}
	return out
}
