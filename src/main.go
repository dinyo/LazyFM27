package main

import (
	"embed"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist/wails
var assets embed.FS

func main() {
	cache, err := os.UserCacheDir()
	if err != nil {
		log.Fatal(err)
	}
	app := &App{dataDir: filepath.Join(cache, "FM27MetaScout")}
	err = wails.Run(&options.App{
		Title: "LazyFM27", Width: 1440, Height: 900, MinWidth: 900, MinHeight: 620,
		AssetServer: &assetserver.Options{Assets: assets, Handler: http.HandlerFunc(app.serveSnapshot)},
		OnStartup:   app.startup,
		Bind:        []interface{}{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}

