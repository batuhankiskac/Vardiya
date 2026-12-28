package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/batuhankiskac/vardiya/data"
	"github.com/batuhankiskac/vardiya/internal/apply"
	"github.com/batuhankiskac/vardiya/internal/autopilot"
	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/fsx"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/insights"
	"github.com/batuhankiskac/vardiya/internal/instance"
	"github.com/batuhankiskac/vardiya/internal/interview"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/qualityscan"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/startup"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
	"github.com/batuhankiskac/vardiya/internal/tray"
	"github.com/batuhankiskac/vardiya/internal/update"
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
	application.RegisterEvent[services.ApplyProgress](services.EventApplyProgress)
	application.RegisterEvent[services.RemindOpen](services.EventRemindOpen)
	application.RegisterEvent[update.Result](services.EventUpdateAvailable)
	application.RegisterEvent[string](services.EventAutopilotFinished)
	application.RegisterEvent[pipeline.AddResult](services.EventJobClipped)
}

// dataDir returns os.UserConfigDir()/Vardiya, creating it. All local data
// (SQLite db now; profile and generated files later) lives there.
func dataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "Vardiya")
	return dir, fsx.PrivateDir(dir)
}

// notificationsSupported reports whether native notifications can start: on
// macOS only from inside an .app bundle, never in the server build.
func notificationsSupported() bool {
	if serverMode {
		return false // no desktop session
	}
	if runtime.GOOS != "darwin" {
		return true
	}
	exe, err := os.Executable()
	return err == nil && strings.Contains(exe, ".app/Contents/MacOS/")
}

// singleInstance keeps one copy of the app running on Windows. On Linux Wails would end
// the app when there is no session bus; there internal/instance does it.
func singleInstance(goos string, show func()) *application.SingleInstanceOptions {
	if goos != "windows" {
		return nil
	}
	return &application.SingleInstanceOptions{
		UniqueID:               "io.github.batuhankiskac.vardiya",
		OnSecondInstanceLaunch: func(application.SecondInstanceData) { show() },
	}
}

func main() {
	dir, err := dataDir()
	if err != nil {
		log.Fatalf("data dir: %v", err)
	}
	// Created before the data folder is touched: on Windows a second start ends
	// here and brings the first window (maybe hidden in the tray) to the front,
	// instead of a second app fetching, spending and reminding next to it.
	var showWindow atomic.Pointer[func()]
	if !instance.Claim(dir, func() bool {
		show := showWindow.Load()
		if show != nil {
			(*show)()
		}
		return show != nil
	}) {
		log.Print("Vardiya is already running")
		return
	}
	app := application.New(application.Options{
		Name:        "Vardiya",
		Description: "Staj ve iş ilanlarını tek yerde toplayan kişisel masaüstü uygulaması",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		SingleInstance: singleInstance(runtime.GOOS, func() {
			if show := showWindow.Load(); show != nil {
				(*show)()
			}
		}),
	})
	// A restore or reset staged by Settings → Veri is applied before the
	// database is opened (the open file cannot be swapped in place).
	backup.AppVersion = Version
	pendingKind, err := backup.ApplyPending(dir)
	if err != nil {
		log.Printf("apply pending %s: %v", pendingKind, err)
	} else if pendingKind != "" {
		log.Printf("applied pending %s", pendingKind)
	}
	st, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer st.Close()
	// Go-side startup steps that used to run inside store.Open / on the store
	// itself (FAZ 6C: the store must not import domain packages). Same order
	// as before: legacy views first, then the backfills.
	if err := startup.MigrateLegacySavedSearches(context.Background(), st); err != nil {
		log.Printf("migrate saved searches: %v", err)
	}

	companies, err := data.Companies()
	if err != nil {
		log.Fatal(err)
	}
	// Declarative (YAML) sources: bundled ones plus <data dir>/sources/*.yaml.
	// A broken file is reported on the Sources screen and never stops startup.
	declared := sources.LoadDeclared(sources.BundledFS(), filepath.Join(dir, "sources"))
	for _, e := range declared.Entries {
		if e.Error != "" {
			log.Printf("declarative source %s: %s", e.File, e.Error)
		}
	}
	companies = append(companies, declared.Companies()...)
	if err := st.SyncCompanies(context.Background(), companies); err != nil {
		log.Printf("sync companies: %v", err) // a full or locked disk: what is stored can still be read
	}

	if n, err := startup.BackfillRoleCategories(context.Background(), st); err != nil {
		log.Printf("role backfill: %v", err)
	} else if n > 0 {
		log.Printf("classified %d jobs by title", n)
	}

	if n, err := startup.BackfillSalaries(context.Background(), st); err != nil {
		log.Printf("salary backfill: %v", err)
	} else if n > 0 {
		log.Printf("parsed salary of %d jobs", n)
	}

	registry := sources.DefaultRegistry()
	declared.Register(registry)
	// The collector's own client is built inside collect.New with both SSRF
	// defenses already installed (webfetch's dial-time public-address guard
	// and per-hop redirect policy) — no wiring needed here since FAZ 6A
	// broke the test import cycle that used to force the setter injection.
	collector := collect.New(st, registry, collect.Options{
		Emit: func(p model.FetchProgress) {
			if app != nil {
				app.Event.Emit(services.EventCollectProgress, p)
			}
		},
	})

	// One polite HTTP client for page fetching (Youthall, "URL ile ekle"):
	// >= 2 s between requests to youthall.com, 1 s elsewhere. NewPoliteClient
	// installs the SSRF dial guard and the per-hop redirect policy at
	// construction; webfetch.New below installs the same policy again with
	// this Fetcher's own robots cache (same behavior, shared cache).
	pageClient := collect.NewPoliteClient(time.Second, map[string]time.Duration{"www.youthall.com": youthall.MinInterval}, 30*time.Second)
	fetcher := webfetch.New(pageClient)
	yt := &youthall.Crawler{Store: st, Fetcher: fetcher}

	// API keys live in the OS keychain only.
	llmMgr := llm.NewManager(llm.NewDeps(st), llm.Keychain{})
	pipe := pipeline.New(st, llmMgr)
	pipe.Emit = func(p model.PipelineProgress) {
		if app != nil {
			app.Event.Emit(services.EventPipelineProgress, p)
		}
	}
	pipeSvc := services.NewPipelineService(pipe, fetcher)

	// Master profile (YAML in the data dir) and matching.
	profFile := profile.File{Path: filepath.Join(dir, profile.FileName)}
	// Installs from before the English UI have no ui.language yet; the
	// frontend would pick English from an English OS locale and surprise a
	// user who has been using the app in Turkish. An existing profile marks
	// such an install, so pin it to Turkish (the user can still switch).
	services.PinOldInstallLanguage(context.Background(), st, profFile, pendingKind == "reset")
	// Process-wide language for Go text rendered without a request context
	// (match reasons, autopilot notes, ...); SetUIState keeps it current.
	i18n.SetCurrent(i18n.FromSettings(context.Background(), st))
	engine := match.NewEngine(st, llmMgr, profFile.Load)
	engine.Embedder = func(ctx context.Context, cfg match.EmbeddingConfig) (match.Embedder, error) {
		return match.ResolveEmbedder(ctx, cfg, llmMgr.Provider)
	}
	engine.Emit = func(p model.MatchProgress) {
		if app != nil {
			app.Event.Emit(services.EventMatchProgress, p)
		}
	}
	// Application packages: quality-routed generation, typst rendering.
	applyEng := &apply.Engine{Store: st, Profile: profFile.Load, LLM: llmMgr, DataDir: dir}
	applyEng.Variant = profFile.ActiveName
	applySvc := services.NewApplyService(applyEng, st, profFile)
	applySvc.Emit = func(p services.ApplyProgress) {
		if app != nil {
			app.Event.Emit(services.EventApplyProgress, p)
		}
	}
	clipSvc := services.NewClipService(st, pipe, llm.Keychain{})
	clipSvc.Emit = func(r pipeline.AddResult) {
		if app != nil {
			app.Event.Emit(services.EventJobClipped, r)
		}
	}
	insightsSvc := services.NewInsightsService(
		&insights.Engine{Store: st, Profile: profFile.Load, LLM: llmMgr},
		&interview.Engine{Store: st, Profile: profFile.Load, LLM: llmMgr},
		st)
	sourceSvc := services.NewSourceService(st, collector, yt)
	sourceSvc.Declared = declared
	sourceSvc.Profile = profFile.Load
	st.HomeCountry = func() string {
		if p, err := profFile.Load(); err == nil && p != nil {
			return p.Basics.Country
		}
		return ""
	}
	jobSvc := services.NewJobService(st)
	jobSvc.Profile = profFile.Load
	sourceSvc.Emit = func(p model.FetchProgress) {
		if app != nil {
			app.Event.Emit(services.EventCollectProgress, p)
		}
	}
	// Quality flags (stale, duplicate, suspicious, no link) are derived data:
	// rebuild them at startup and after every fetch run.
	scanQuality := func() {
		if _, err := qualityscan.Run(context.Background(), st, time.Now()); err != nil {
			log.Printf("quality scan: %v", err)
		}
	}
	go func() {
		// One-time: fold pre-alignment feed rows into their ATS jobs, then scan.
		if n, err := collect.MergeFeedDuplicatesOnce(context.Background(), st, time.Now()); err != nil {
			log.Printf("feed duplicate cleanup: %v", err)
		} else if n > 0 {
			log.Printf("feed duplicate cleanup: merged %d jobs", n)
		}
		if n, err := collect.ReadTitlesAgainOnce(context.Background(), st); err != nil {
			log.Printf("reading titles again: %v", err)
		} else if n > 0 {
			log.Printf("reading titles again: corrected %d jobs", n)
		}
		scanQuality()
	}()

	// Autopilot: filters, extracts and reranks only the jobs a fetch brought
	// in, within daily budgets. It owns extraction of new jobs while it is on.
	ap := autopilot.New(st, profFile.Load, pipe, engine)
	// Every funnel run ends with "autopilot:finished" (after its log row is
	// committed), so the Today screen can reload what the run wrote.
	ap.Emit = func(trigger string) {
		if app != nil {
			app.Event.Emit(services.EventAutopilotFinished, trigger)
		}
	}
	ap.Busy = func() string {
		switch {
		case collector.Progress().Running:
			return i18n.L("busy.fetch")
		case engine.Active():
			return i18n.L("busy.match")
		}
		if yt, err := sourceSvc.YouthallStatus(context.Background()); err == nil && yt.Running {
			return i18n.L("busy.youthall")
		}
		return ""
	}
	autopilotSvc := services.NewAutopilotService(ap, st)
	todaySvc := services.NewTodayService(st, ap)
	sourceSvc.AfterRun = func(since string) {
		if p, err := profFile.Load(); err == nil {
			if err := match.Recheck(context.Background(), st, p, time.Now()); err != nil {
				log.Printf("recheck excluded jobs: %v", err)
			}
		}
		if autopilotSvc.Enabled(context.Background()) {
			autopilotSvc.Kick("fetch")
		} else {
			pipeSvc.ExtractNewSince(context.Background(), since)
		}
		scanQuality()
	}

	trackerSvc := services.NewTrackerService(st)
	trackerSvc.Profile = jobSvc.Profile
	remindSvc := services.NewRemindService(st)
	ap.Quiet, sourceSvc.Quiet = remindSvc.Quiet, remindSvc.Quiet
	programsSvc := services.NewProgramsService(st, profFile.Load, fetcher)
	programsSvc.Quiet = remindSvc.Quiet
	// macOS notifications need a bundle identifier: a bare binary (go run,
	// bin/vardiya) makes the notification service fail at startup, so skip it.
	var notifier *notifications.NotificationService
	if notificationsSupported() {
		notifier = notifications.New()
		// trackerSvc.Send stays nil on purpose: deadline, next-step and follow-up
		// reminders are owned by remindSvc (quiet hours, switches, lead times);
		// the old hourly tracker loop would notify twice. Programs keep the plain sender.
		programsSvc.Send = func(n tracker.Notice) error {
			return notifier.SendNotification(notifications.NotificationOptions{ID: n.Key, Title: n.Title, Body: n.Body})
		}
		sourceSvc.Notify = func(key, title, body string) error {
			return notifier.SendNotification(notifications.NotificationOptions{ID: key, Title: title, Body: body})
		}
		ap.Notify = func(title, body string) error {
			return notifier.SendNotification(notifications.NotificationOptions{
				ID: "autopilot:" + time.Now().Format(time.RFC3339Nano), Title: title, Body: body})
		}
	}

	if notifier != nil {
		remindSvc.Notifier = notifier
	}
	updateSvc := services.NewUpdateService(st, Version)
	appSvc := services.NewAppService(st, profFile, llmMgr)

	matchSvc := services.NewMatchService(engine, st, profFile)
	// The first-launch fetch (SourceService.ServiceStartup) and the
	// onboarding's "first jobs" run share one collector: the onboarding waits
	// for a running fetch or reuses a fresh one instead of starting another.
	svcs := []application.Service{
		application.NewService(remindSvc),
		application.NewService(updateSvc),
		application.NewService(jobSvc),
		application.NewService(sourceSvc),
		application.NewService(services.NewSettingsService(st, llmMgr)),
		application.NewService(pipeSvc),
		application.NewService(services.NewProfileService(profFile, st, llmMgr)),
		application.NewService(matchSvc),
		application.NewService(services.NewOnboardingService(sourceSvc, matchSvc)),
		application.NewService(applySvc),
		application.NewService(trackerSvc),
		application.NewService(programsSvc),
		application.NewService(autopilotSvc),
		application.NewService(todaySvc),
		application.NewService(insightsSvc),
		application.NewService(&services.SystemService{DataDir: dir, Version: Version}),
		application.NewService(services.NewSavedSearchService(st)),
		application.NewService(appSvc),
		application.NewService(services.NewDataService(st, dir, Version)),
		application.NewService(services.NewEmailService(st, pipe, fetcher, llm.Keychain{})),
		application.NewService(services.NewQualityService(st)),
		application.NewService(clipSvc),
	}
	if notifier != nil {
		svcs = append(svcs, application.NewService(notifier))
	}

	for _, svc := range svcs {
		app.RegisterService(svc)
	}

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

	remindSvc.Show = func() { tray.ShowWindow(win) }
	showWindow.Store(&remindSvc.Show)
	app.OnShutdown(func() { showWindow.Store(nil) }) // a start from now on waits for the end
	remindSvc.Emit = func(o services.RemindOpen) { app.Event.Emit(services.EventRemindOpen, o) }
	updateSvc.Emit = func(r update.Result) { app.Event.Emit(services.EventUpdateAvailable, r) }
	updateSvc.OpenURL = func(u string) error { return app.Browser.OpenURL(u) }
	if notifier != nil {
		notifier.OnNotificationResponse(remindSvc.HandleResponse)
	}

	trayMenu := tray.Setup(app, tray.Options{
		Window:            win,
		FetchAll:          sourceSvc.FetchAll,
		BackgroundEnabled: func() bool { return trackerSvc.BackgroundEnabled(context.Background()) },
		Lang:              i18n.FromSettings(context.Background(), st),
	})
	remindSvc.OnToday = trayMenu.SetToday
	// The UI stores ui.language (Settings → Dil / Language, or first launch); relabel the tray live.
	// Quality flags are persisted as text, so rescan to rewrite them in the new language.
	appSvc.OnLanguage = func(lang string) {
		trayMenu.SetLanguage(lang)
		go scanQuality()
	}
	// Ask for notification permission once; a refusal just means no popups.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		if notifier == nil {
			return
		}
		if ok, err := notifier.CheckNotificationAuthorization(); err == nil && !ok {
			if _, err := notifier.RequestNotificationAuthorization(); err != nil {
				log.Printf("notification authorization: %v", err)
			}
		}
	})

	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
