// Package winstate keeps the remembered window geometry. It is plain data and
// arithmetic so the "is this position still on a screen" rule is testable
// without a window system.
package winstate

import (
	"encoding/json"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Key is the settings key the geometry is stored under. It aliases the model
// constant (see model/settings.go) so the literal has one owner.
const Key = model.SettingUIWindow

// Minimum window size; mirrors the Wails MinWidth/MinHeight in main.go.
const (
	MinWidth  = 960
	MinHeight = 600
)

// State is a window's size and position in screen coordinates.
type State struct {
	Width     int  `json:"w"`
	Height    int  `json:"h"`
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Maximised bool `json:"max,omitempty"`
}

// Rect is a screen's work area.
type Rect struct{ X, Y, Width, Height int }

// Parse decodes a stored value; ok is false for empty or unusable data.
func Parse(raw string) (State, bool) {
	var s State
	if raw == "" || json.Unmarshal([]byte(raw), &s) != nil {
		return State{}, false
	}
	if s.Width < MinWidth || s.Height < MinHeight {
		return State{}, false
	}
	return s, true
}

// Encode renders the state for storage.
func (s State) Encode() string {
	b, _ := json.Marshal(s)
	return string(b)
}

// Fit clamps the state to the given screens. The size is capped to the
// largest screen. posOK is false when the saved position is not visible on
// any screen (a monitor was unplugged); the caller then centres the window
// instead of placing it off-screen.
func (s State) Fit(screens []Rect) (fitted State, posOK bool) {
	fitted = s
	if len(screens) == 0 {
		return fitted, false
	}
	// The window is visible when its title-bar centre is inside a screen.
	cx, cy := s.X+s.Width/2, s.Y+20
	for _, r := range screens {
		if cx >= r.X && cx < r.X+r.Width && cy >= r.Y && cy < r.Y+r.Height {
			// Cut to the screen, it starts at its edge, else it hangs over the other.
			if fitted.Width > r.Width {
				fitted.Width, fitted.X = r.Width, r.X
			}
			if fitted.Height > r.Height {
				fitted.Height, fitted.Y = r.Height, r.Y
			}
			return fitted, true
		}
	}
	// Off-screen: keep the size, capped to the first (primary) screen.
	r := screens[0]
	if fitted.Width > r.Width {
		fitted.Width = r.Width
	}
	if fitted.Height > r.Height {
		fitted.Height = r.Height
	}
	return fitted, false
}
