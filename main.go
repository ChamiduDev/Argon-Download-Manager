package main

import (
	"embed"
	"log"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"flashget-go/internal/app"
	"flashget-go/internal/system"
)

//go:embed all:frontend
var assets embed.FS

//go:embed all:extension
var extensionAssets embed.FS

//go:embed build/windows/icon.ico
var trayIcon []byte

//go:embed wails.json
var wailsConfig []byte

func main() {
	system.SetCurrentVersionFromWailsJSON(wailsConfig)
	application := app.New()
	if application.TryForwardToRunningInstance(os.Args[1:]) {
		return
	}
	application.SetExtensionFS(extensionAssets)
	application.SetTrayIcon(trayIcon)
	application.SetInitialArgs(os.Args[1:])

	err := wails.Run(&options.App{
		Title:     "Argon Download Manager",
		Width:     1120,
		Height:    720,
		MinWidth:  780,
		MinHeight: 520,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: false,
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "com.argon.downloadmanager",
			OnSecondInstanceLaunch: application.OnSecondInstance,
		},
		OnStartup:     application.Startup,
		OnDomReady:    application.DomReady,
		OnBeforeClose: application.BeforeClose,
		OnShutdown:    application.Shutdown,
		Bind: []interface{}{
			application,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
