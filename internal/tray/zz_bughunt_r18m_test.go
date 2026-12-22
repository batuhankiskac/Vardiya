package tray

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// maxWindow is a maximised window, hidden in the tray. Restore does what
// WebviewWindow.Restore does in Wails v3.1.0: it un-maximises.
type maxWindow struct {
	application.Window
	visible, maximised bool
}

func (w *maxWindow) Show() application.Window { w.visible = true; return w }
func (w *maxWindow) UnMinimise()              {}
func (w *maxWindow) Restore()                 { w.maximised = false }
func (w *maxWindow) Focus()                   {}

func TestBughuntR18MShowKeepsMaximised(t *testing.T) {
	w := &maxWindow{maximised: true}
	ShowWindow(w)
	if !w.visible || !w.maximised {
		t.Errorf("visible %v, maximised %v; want both", w.visible, w.maximised)
	}
}
