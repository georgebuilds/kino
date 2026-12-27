package main

import (
	"embed"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

func main() {
	kino := NewApp()
	desktop := application.New(application.Options{
		Name:     "kino",
		Icon:     icon,
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Services: []application.Service{application.NewService(kino)},
		Mac:      application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	kino.desktop = desktop
	kino.window = desktop.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:                      "kino",
		Width:                      1024,
		Height:                     768,
		MinWidth:                   800,
		MinHeight:                  600,
		BackgroundColour:           application.NewRGB(13, 18, 16), // --color-bg dark
		DefaultContextMenuDisabled: true,
	})
	if err := desktop.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
