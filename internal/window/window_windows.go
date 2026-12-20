//go:build windows

package window

import (
	"context"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows uses its own placement calls rather than Wails' position ones:
// those read absolute coordinates but set them relative to the current
// monitor, so a window on a second screen would come back on the first.
// SetWindowPlacement also pulls the window back into view when the screen it
// was on is gone.
var (
	user32             = windows.NewLazySystemDLL("user32.dll")
	getWindowPlacement = user32.NewProc("GetWindowPlacement")
	setWindowPlacement = user32.NewProc("SetWindowPlacement")
	getWindowRect      = user32.NewProc("GetWindowRect")
	monitorFromWindow  = user32.NewProc("MonitorFromWindow")
	getMonitorInfo     = user32.NewProc("GetMonitorInfoW")
)

const (
	swHide              = 0
	swShowNormal        = 1
	swShowMinimized     = 2
	swShowMaximized     = 3
	restoreToMaximized  = 2 // WPF_RESTORETOMAXIMIZED
	nearestMonitor      = 2 // MONITOR_DEFAULTTONEAREST
	wailsWindowClass    = "wailsWindow"
	maxWindowClassChars = 256
)

type point struct{ X, Y int32 }

type placement struct {
	Length, Flags, ShowCmd uint32
	Min, Max               point
	Normal                 windows.Rect
}

type monitorInfo struct {
	Size          uint32
	Monitor, Work windows.Rect
	Flags         uint32
}

// Size is the size to create the window with. Windows keeps the default and
// lets Restore set the exact bounds, which are in physical pixels.
func (s State) Size(width, height int) (int, int) { return width, height }

// Restore puts the window back. It runs before the window is first shown.
func Restore(_ context.Context, s State) {
	hwnd := find()
	if hwnd == 0 || s.Width == 0 {
		return
	}
	p, ok := placementOf(hwnd)
	if !ok {
		return
	}
	if !windows.IsWindowVisible(hwnd) {
		p.ShowCmd = swHide // Wails shows it once the page has loaded
	}
	p.Normal = windows.Rect{
		Left: int32(s.X), Top: int32(s.Y),
		Right: int32(s.X + s.Width), Bottom: int32(s.Y + s.Height),
	}
	// Twice: moving to a screen with another scale makes Windows resize the
	// window on arrival. The second call, already there, sets the real size.
	for range 2 {
		setWindowPlacement.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&p)))
	}
}

func capture(_ context.Context, _ State) (State, bool) {
	hwnd := find()
	if hwnd == 0 {
		return State{}, false
	}
	p, ok := placementOf(hwnd)
	if !ok {
		return State{}, false
	}
	r := p.Normal
	if p.ShowCmd == swShowNormal {
		// A window snapped to half the screen keeps its old bounds in the
		// placement: use the ones on screen instead.
		r = onScreen(hwnd, r)
	}
	return State{
		X: int(r.Left), Y: int(r.Top),
		Width: int(r.Right - r.Left), Height: int(r.Bottom - r.Top),
		Maximised: p.ShowCmd == swShowMaximized ||
			p.ShowCmd == swShowMinimized && p.Flags&restoreToMaximized != 0,
	}, true
}

// onScreen is the window's visible bounds in placement coordinates, which
// leave out a taskbar at the top or left of the screen.
func onScreen(hwnd windows.HWND, fallback windows.Rect) windows.Rect {
	var r windows.Rect
	if ok, _, _ := getWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&r))); ok == 0 {
		return fallback
	}
	monitor, _, _ := monitorFromWindow.Call(uintptr(hwnd), nearestMonitor)
	m := monitorInfo{}
	m.Size = uint32(unsafe.Sizeof(m))
	if ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&m))); ok == 0 {
		return fallback
	}
	dx, dy := m.Work.Left-m.Monitor.Left, m.Work.Top-m.Monitor.Top
	return windows.Rect{Left: r.Left - dx, Top: r.Top - dy, Right: r.Right - dx, Bottom: r.Bottom - dy}
}

func placementOf(hwnd windows.HWND) (placement, bool) {
	p := placement{}
	p.Length = uint32(unsafe.Sizeof(p))
	ok, _, _ := getWindowPlacement.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&p)))
	return p, ok != 0
}

// find is this process's main window; Wails doesn't expose its handle.
func find() windows.HWND {
	var found windows.HWND
	pid := windows.GetCurrentProcessId()
	visit := windows.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		var owner uint32
		windows.GetWindowThreadProcessId(hwnd, &owner)
		if owner != pid {
			return 1
		}
		var class [maxWindowClassChars]uint16
		n, err := windows.GetClassName(hwnd, &class[0], maxWindowClassChars)
		if err != nil || windows.UTF16ToString(class[:n]) != wailsWindowClass {
			return 1
		}
		found = hwnd
		return 0 // stop looking
	})
	_ = windows.EnumWindows(visit, nil) // reports an error when stopped early
	return found
}
