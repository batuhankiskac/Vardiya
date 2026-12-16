package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/data"
	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/services"
)

// Version is the app version shown in the UI.
const Version = "0.1.0"

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Registering the event lets the binding generator emit a typed TS API.
	application.RegisterEvent[model.FetchProgress](services.EventCollectProgress)
}

// dataDir returns os.UserConfigDir()/Vardiya, creating it. All local data
// (SQLite db now; profile and generated files later) lives there.
func dataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "Vardiya")
	return dir, os.MkdirAll(dir, 0o755)
}

func main() {
	dir, err := dataDir()
	if err != nil {
		log.Fatalf("data dir: %v", err)
	}
	st, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer st.Close()

	companies, err := data.Companies()
	if err != nil {
		log.Fatal(err)
	}
	if err := st.SyncCompanies(context.Background(), companies); err != nil {
		log.Fatalf("sync companies: %v", err)
	}

	// The collector emits progress through the app, which does not exist yet;
	// the closure reads app at emit time (only after Run starts).
	var app *application.App
	collector := collect.New(st, sources.DefaultRegistry(), collect.Options{
		Emit: func(p model.FetchProgress) {
			if app != nil {
				app.Event.Emit(services.EventCollectProgress, p)
			}
		},
	})

	app = application.New(application.Options{
		Name:        "Vardiya",
		Description: "Staj ve iş ilanlarını tek yerde toplayan kişisel masaüstü uygulaması",
		Services: []application.Service{
			application.NewService(services.NewJobService(st)),
			application.NewService(services.NewSourceService(st, collector)),
			application.NewService(&services.SystemService{DataDir: dir, Version: Version}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Vardiya",
		Width:     1280,
		Height:    800,
		MinWidth:  960,
		MinHeight: 600,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 40,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(17, 17, 19),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
