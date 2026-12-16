package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/data"
	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
	"github.com/batuhankiskac/vardiya/internal/winstate"
	"github.com/batuhankiskac/vardiya/internal/youthall"
	"github.com/batuhankiskac/vardiya/services"
)

// Version is the app version shown in the UI.
const Version = collect.AppVersion

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Registering the event lets the binding generator emit a typed TS API.
	application.RegisterEvent[model.FetchProgress](services.EventCollectProgress)
	application.RegisterEvent[model.PipelineProgress](services.EventPipelineProgress)
	application.RegisterEvent[model.MatchProgress](services.EventMatchProgress)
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
	// A restore or reset staged by Settings → Veri is applied before the
	// database is opened (the open file cannot be swapped in place).
	if kind, err := backup.ApplyPending(dir); err != nil {
		log.Printf("apply pending %s: %v", kind, err)
	} else if kind != "" {
		log.Printf("applied pending %s", kind)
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

	if n, err := st.BackfillRoleCategory(context.Background()); err != nil {
		log.Printf("role backfill: %v", err)
	} else if n > 0 {
		log.Printf("classified %d jobs by title", n)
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

	// One polite HTTP client for page fetching (Youthall, "URL ile ekle"):
	// >= 2 s between requests to youthall.com, 1 s elsewhere.
	pageClient := collect.NewPoliteClient(time.Second, map[string]time.Duration{"www.youthall.com": youthall.MinInterval}, 30*time.Second)
	fetcher := webfetch.New(pageClient)
	yt := &youthall.Crawler{Store: st, Fetcher: fetcher}

	// API keys live in the OS keychain only.
	llmMgr := llm.NewManager(st, llm.Keychain{})
	pipe := pipeline.New(st, llmMgr)
	pipe.Emit = func(p model.PipelineProgress) {
		if app != nil {
			app.Event.Emit(services.EventPipelineProgress, p)
		}
	}
	pipeSvc := services.NewPipelineService(pipe, fetcher)

	// Master profile (YAML in the data dir) and matching.
	profFile := profile.File{Path: filepath.Join(dir, profile.FileName)}
	engine := match.NewEngine(st, llmMgr, profFile.Load)
	engine.Embedder = func(ctx context.Context, cfg match.EmbeddingConfig) (match.Embedder, error) {
		return match.ResolveEmbedder(ctx, cfg, llmMgr.Provider)
	}
	engine.Emit = func(p model.MatchProgress) {
		if app != nil {
			app.Event.Emit(services.EventMatchProgress, p)
		}
	}
	sourceSvc := services.NewSourceService(st, collector, yt)
	sourceSvc.Emit = func(p model.FetchProgress) {
		if app != nil {
			app.Event.Emit(services.EventCollectProgress, p)
		}
	}
	sourceSvc.AfterRun = func(since string) { pipeSvc.ExtractNewSince(context.Background(), since) }

	app = application.New(application.Options{
		Name:        "Vardiya",
		Description: "Staj ve iş ilanlarını tek yerde toplayan kişisel masaüstü uygulaması",
		Services: []application.Service{
			application.NewService(services.NewJobService(st)),
			application.NewService(sourceSvc),
			application.NewService(services.NewSettingsService(st, llmMgr)),
			application.NewService(pipeSvc),
			application.NewService(services.NewProfileService(profFile, st, llmMgr)),
			application.NewService(services.NewMatchService(engine, st, profFile)),
			application.NewService(&services.SystemService{DataDir: dir, Version: Version}),
			application.NewService(services.NewSavedSearchService(st)),
			application.NewService(services.NewAppService(st, profFile, llmMgr)),
			application.NewService(services.NewDataService(st, dir, Version)),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	winOpts := application.WebviewWindowOptions{
		Title:     "Vardiya",
		Width:     1280,
		Height:    800,
		MinWidth:  winstate.MinWidth,
		MinHeight: winstate.MinHeight,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 40,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(17, 17, 19),
		URL:              "/",
	}
	saved, hasSaved := restoreWindow(st, &winOpts)
	win := app.Window.NewWithOptions(winOpts)
	trackWindow(st, win)
	if hasSaved && saved.Maximised {
		win.Maximise()
	}

	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
