// Command lanbeam is the desktop app: encrypted file and text sharing on the local network.
package main

import (
	"embed"
	"io"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

var version = "0.1.0"

func main() {
	log.SetOutput(io.Discard)
	app := newApp()
	err := wails.Run(&options.App{
		Title:            "lanbeam",
		Width:            1180,
		Height:           780,
		MinWidth:         860,
		MinHeight:        580,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 245, G: 250, B: 248, A: 255},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind:             []any{app},
		DragAndDrop:      &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "io.github.rrachitp.lanbeam",
			OnSecondInstanceLaunch: app.focus,
		},
		Windows: &windows.Options{
			Theme:                windows.SystemDefault,
			WebviewUserDataPath:  "",
			DisableWindowIcon:    false,
			WebviewIsTransparent: false,
		},
	})
	if err != nil {
		println("lanbeam:", err.Error())
	}
}
