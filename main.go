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

	bg := &options.RGBA{R: 11, G: 9, B: 10, A: 255} // matches --bg, no white flash
	err = wails.Run(&options.App{
		Title:            "thynote",
		Width:            1160,
		Height:           640,
		MinWidth:         560,
		MinHeight:        360,
		AssetServer:      &assetserver.Options{Assets: assets, Middleware: a.MediaMiddleware},
		BackgroundColour: bg,
		OnStartup:        a.Startup,
		OnShutdown:       a.Shutdown,
		Bind:             a.Bindings(),
		Windows: &windows.Options{
			Theme:                windows.Dark,
			WebviewIsTransparent: false,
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
