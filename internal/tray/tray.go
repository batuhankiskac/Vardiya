// Package tray wires the system tray icon and the "keep running in the
// background" close behaviour.
//
// Invariant: closing the window only hides it when the tray exists AND the
// user enabled "Arka planda çalış"; otherwise the close proceeds as before
// (and, with ApplicationShouldTerminateAfterLastWindowClosed, quits on macOS).
package tray

import (
	_ "embed"
	"fmt"
	"log/slog"
	"runtime"
	"sync"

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

// Setup creates the tray icon with its menu and installs the close hook. The
// returned function updates the "Bugün: N hatırlatma" menu entry; it is safe
// to call from any goroutine.
func Setup(app *application.App, o Options) (setToday func(n int)) {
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
	today := menu.Add("Bugün: 0 hatırlatma")
	today.OnClick(func(*application.Context) { show() })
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

	var mu sync.Mutex
	return func(n int) {
		mu.Lock()
		defer mu.Unlock()
		today.SetLabel(fmt.Sprintf("Bugün: %d hatırlatma", n))
		menu.Update()
	}
}
