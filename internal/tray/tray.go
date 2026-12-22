// Package tray wires the system tray icon and the "keep running in the
// background" close behaviour.
//
// Invariant: closing the window only hides it when the tray exists AND the
// user enabled "Arka planda çalış"; otherwise the close proceeds as before
// (and, with ApplicationShouldTerminateAfterLastWindowClosed, quits on macOS).
// Menu labels follow the UI language (internal/i18n) and are relabelled live
// by SetLanguage.
package tray

import (
	_ "embed"
	"log/slog"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/batuhankiskac/vardiya/internal/i18n"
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
	// Lang is the UI language at startup ("" = Turkish).
	Lang string
}

// Labels are the menu texts for one language and reminder count.
type Labels struct {
	Open, FetchAll, Today, Quit string
}

// MenuLabels builds the menu texts (pure; used by Setup and tests).
func MenuLabels(lang string, today int) Labels {
	return Labels{
		Open:     i18n.T(lang, "tray.open"),
		FetchAll: i18n.T(lang, "tray.fetchAll"),
		Today:    i18n.TN(lang, "tray.today", today, today),
		Quit:     i18n.T(lang, "tray.quit"),
	}
}

// Tray updates the menu after Setup. Its methods are safe from any goroutine.
type Tray struct {
	mu                       sync.Mutex
	menu                     *application.Menu
	open, fetch, today, quit *application.MenuItem
	lang                     string
	count                    int
}

// SetToday updates the "Bugün: N hatırlatma" entry.
func (t *Tray) SetToday(n int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.count = n
	t.relabel()
}

// SetLanguage relabels the whole menu (called when ui.language changes).
func (t *Tray) SetLanguage(lang string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lang = i18n.Normalize(lang)
	t.relabel()
}

// relabel applies the labels; t.mu must be held.
func (t *Tray) relabel() {
	l := MenuLabels(t.lang, t.count)
	t.open.SetLabel(l.Open)
	t.fetch.SetLabel(l.FetchAll)
	t.today.SetLabel(l.Today)
	t.quit.SetLabel(l.Quit)
	t.menu.Update()
}

// ShowWindow brings a hidden or minimised window to the front. Restore would
// also take it out of the maximised or full-screen state.
func ShowWindow(w application.Window) {
	w.Show()
	w.UnMinimise()
	w.Focus()
}

// Setup creates the tray icon with its menu and installs the close hook.
func Setup(app *application.App, o Options) *Tray {
	st := app.SystemTray.New()
	if runtime.GOOS == "darwin" {
		st.SetTemplateIcon(icon)
	} else {
		st.SetIcon(icon)
	}
	st.SetTooltip("Vardiya")

	show := func() { ShowWindow(o.Window) }
	lang := i18n.Normalize(o.Lang)
	l := MenuLabels(lang, 0)
	menu := app.NewMenu()
	t := &Tray{menu: menu, lang: lang}
	t.open = menu.Add(l.Open)
	t.open.OnClick(func(*application.Context) { show() })
	t.fetch = menu.Add(l.FetchAll)
	t.fetch.OnClick(func(*application.Context) {
		if err := o.FetchAll(); err != nil {
			slog.Warn("tray fetch all", "err", err)
		}
	})
	t.today = menu.Add(l.Today)
	t.today.OnClick(func(*application.Context) { show() })
	menu.AddSeparator()
	t.quit = menu.Add(l.Quit)
	t.quit.OnClick(func(*application.Context) { app.Quit() })
	st.SetMenu(menu)
	st.OnClick(show)

	o.Window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if o.BackgroundEnabled != nil && o.BackgroundEnabled() {
			o.Window.Hide()
			e.Cancel()
		}
	})
	return t
}
