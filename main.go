package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"flashget-go/internal/app"
)

//go:embed all:frontend
var assets embed.FS

//go:embed all:extension
var extensionAssets embed.FS

func main() {
	application := app.New()
	application.SetExtensionFS(extensionAssets)

	err := wails.Run(&options.App{
		Title:     "Argon Download Manager",
		Width:     1120,
		Height:    720,
		MinWidth:  780,
		MinHeight: 520,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:  application.Startup,
		OnShutdown: application.Shutdown,
		Bind: []interface{}{
			application,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
