package main

import (
	"embed"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"thynote/internal/app"
	"thynote/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if len(os.Args) > 1 {
		os.Exit(runCLI(os.Args[1:]))
	}

	dbPath, err := store.DefaultPath()
	if err != nil {
		fatal(err)
	}
	a, err := app.New(dbPath)
	if err != nil {
		fatal(err)
	}

	look := a.StartupLook()
	r, g, b, light := look.Background()
	bg := &options.RGBA{R: r, G: g, B: b, A: 255} // the theme's --bg, so no flash on open
	titleBar := windows.Dark
	if light {
		titleBar = windows.Light
	}
	win := a.SavedWindow()
	width, height := win.Size(1160, 640)
	startState := options.Normal
	if win.Maximised {
		startState = options.Maximised
	}
	err = wails.Run(&options.App{
		Title:            "thynote",
		Width:            width,
		Height:           height,
		MinWidth:         560,
		MinHeight:        360,
		WindowStartState: startState,
		AssetServer:      &assetserver.Options{Assets: assets, Middleware: a.MediaMiddleware},
		BackgroundColour: bg,
		OnStartup:        a.Startup,
		OnBeforeClose:    a.BeforeClose,
		OnShutdown:       a.Shutdown,
		Bind:             a.Bindings(),
		Windows: &windows.Options{
			Theme:                titleBar,
			WebviewIsTransparent: false,
			// The app zooms itself (lib/zoom.ts): Wails disables the webview's
			// zoom keys in production, so native zoom would only half-work.
			IsZoomControlEnabled: false,
		},
	})
	if err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "thynote:", err)
	os.Exit(1)
}
