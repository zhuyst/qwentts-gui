package main

import (
	"embed"
	_ "embed"
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	os.RemoveAll(resultDir)

	serivce := NewTTSService()
	app := application.New(application.Options{
		Name:        "巫女酱子千问TTS",
		Description: "巫女酱子千问TTS GUI",
		Services: []application.Service{
			application.NewService(serivce),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: "./tmp/",
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	serivce.Init(app)

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "巫女酱子千问TTS",
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(27, 38, 54),
		URL:              "/",
		Width:            1100,
		Height:           620,
	})

	err := app.Run()
	if err != nil {
		log.Fatal(err)
	}
}
