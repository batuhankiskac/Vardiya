// Package tray wires the system tray icon and the "keep running in the
// background" close behaviour.
//
// Invariant: closing the window only hides it when the tray exists AND the
// user enabled "Arka planda çalış"; otherwise the close proceeds as before
// (and, with ApplicationShouldTerminateAfterLastWindowClosed, quits on macOS).
package tray

import (
	_ "embed"
	"log/slog"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed tray.png
var icon []byte

// Options configures Setup.
type Options struct {
	Window application.Window
	// FetchAll starts a collection run over all sources (errors are logged).
	FetchAll func() error
	// BackgroundEnabled reports the user's "Arka planda çalış" setting.
	BackgroundEnabled func() bool
}

// Setup creates the tray icon with its menu and installs the close hook.
func Setup(app *application.App, o Options) {
	t := app.SystemTray.New()
	if runtime.GOOS == "darwin" {
		t.SetTemplateIcon(icon)
	} else {
		t.SetIcon(icon)
	}
	t.SetTooltip("Vardiya")

	show := func() {
		o.Window.Show()
		o.Window.Restore()
		o.Window.Focus()
	}
	menu := app.NewMenu()
	menu.Add("Vardiya'yı aç").OnClick(func(*application.Context) { show() })
	menu.Add("Tümünü çek").OnClick(func(*application.Context) {
		if err := o.FetchAll(); err != nil {
			slog.Warn("tray fetch all", "err", err)
		}
	})
	menu.AddSeparator()
	menu.Add("Çıkış").OnClick(func(*application.Context) { app.Quit() })
	t.SetMenu(menu)
	t.OnClick(show)

	o.Window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if o.BackgroundEnabled != nil && o.BackgroundEnabled() {
			o.Window.Hide()
			e.Cancel()
		}
	})
}
