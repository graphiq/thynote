//go:build !windows

package window

import (
	"context"
	goruntime "runtime"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Size is the size to create the window with: the saved one, else the default.
func (s State) Size(width, height int) (int, int) {
	if s.Width == 0 {
		return width, height
	}
	return s.Width, s.Height
}

// Restore puts the window back where it was; its size is set on creation.
// Linux leaves placement to the window manager: Wayland doesn't let an app
// choose, and on X11 Wails reads and sets positions from different origins.
func Restore(ctx context.Context, s State) {
	if goruntime.GOOS != "darwin" || s.Width == 0 || s.Maximised {
		return
	}
	screens, err := runtime.ScreenGetAll(ctx)
	if err != nil {
		return
	}
	for _, screen := range screens {
		if screen.IsCurrent {
			// The screen may be smaller than last time: keep it all in view.
			x := min(max(s.X, 0), max(screen.Size.Width-s.Width, 0))
			y := min(max(s.Y, 0), max(screen.Size.Height-s.Height, 0))
			runtime.WindowSetPosition(ctx, x, y)
			return
		}
	}
}

func capture(ctx context.Context, last State) (State, bool) {
	if !runtime.WindowIsNormal(ctx) {
		// Its bounds are the screen's now: keep those to go back to.
		last.Maximised = runtime.WindowIsMaximised(ctx)
		return last, last.Width > 0
	}
	var s State
	s.X, s.Y = runtime.WindowGetPosition(ctx)
	s.Width, s.Height = runtime.WindowGetSize(ctx)
	return s, s.Width > 0 && s.Height > 0
}
