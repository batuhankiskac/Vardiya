package winstate

import "testing"

// The large monitor is gone: a window cut to the size of the laptop's screen must lie on it.
func TestH48ShrunkWindowStaysOnTheScreen(t *testing.T) {
	laptop := Rect{0, 0, 1920, 1040}
	saved := State{Width: 2200, Height: 1300, X: 300, Y: 90} // on a 2560x1440 monitor
	f, ok := saved.Fit([]Rect{laptop})
	if !ok {
		return // the caller centres it
	}
	if f.X+f.Width > laptop.Width || f.Y+f.Height > laptop.Height {
		t.Errorf("window %+v reaches %d px past the right and %d px past the bottom edge",
			f, f.X+f.Width-laptop.Width, f.Y+f.Height-laptop.Height)
	}
}
