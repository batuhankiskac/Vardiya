package main

import (
	"context"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/winstate"
)

// restoreWindow applies the remembered size (and position, when still on a
// screen) to the window options. It must run before the window is created.
func restoreWindow(st *store.Store, opts *application.WebviewWindowOptions) (winstate.State, bool) {
	raw, err := st.GetSetting(context.Background(), winstate.Key)
	if err != nil {
		return winstate.State{}, false
	}
	saved, ok := winstate.Parse(raw)
	if !ok {
		return winstate.State{}, false
	}
	var screens []winstate.Rect
	if app := application.Get(); app != nil {
		for _, s := range app.Screen.GetAll() {
			screens = append(screens, winstate.Rect{X: s.WorkArea.X, Y: s.WorkArea.Y, Width: s.WorkArea.Width, Height: s.WorkArea.Height})
		}
	}
	fitted, posOK := saved.Fit(screens)
	opts.Width, opts.Height = fitted.Width, fitted.Height
	if posOK {
		opts.InitialPosition = application.WindowXY
		opts.X, opts.Y = fitted.X, fitted.Y
	}
	return fitted, true
}

// trackWindow stores the window geometry shortly after the user stops
// moving or resizing it. A maximised window keeps its previous normal
// geometry so un-maximising returns to it.
func trackWindow(st *store.Store, win *application.WebviewWindow) {
	var mu sync.Mutex
	var timer *time.Timer
	save := func() {
		if win.IsMinimised() || win.IsFullscreen() {
			return
		}
		cur := winstate.State{Maximised: win.IsMaximised()}
		cur.Width, cur.Height = win.Size()
		cur.X, cur.Y = win.Position()
		if cur.Maximised {
			if raw, err := st.GetSetting(context.Background(), winstate.Key); err == nil {
				if prev, ok := winstate.Parse(raw); ok {
					prev.Maximised = true
					cur = prev
				}
			}
		}
		if cur.Width < winstate.MinWidth || cur.Height < winstate.MinHeight {
			return
		}
		_ = st.SetSetting(context.Background(), winstate.Key, cur.Encode())
	}
	schedule := func(*application.WindowEvent) {
		mu.Lock()
		defer mu.Unlock()
		if timer != nil {
			timer.Stop()
		}
		timer = time.AfterFunc(600*time.Millisecond, save)
	}
	win.OnWindowEvent(events.Common.WindowDidResize, schedule)
	win.OnWindowEvent(events.Common.WindowDidMove, schedule)
	win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { save() })
}
