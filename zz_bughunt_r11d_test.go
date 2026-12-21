package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Closing the window can leave the app in the tray; starting it again on
// Windows must show that window, not run a second copy.
func TestBughuntR11DSingleInstance(t *testing.T) {
	shown := 0
	o := singleInstance("windows", func() { shown++ })
	if o == nil || o.UniqueID == "" {
		t.Fatal("a second copy may run on Windows")
	}
	o.OnSecondInstanceLaunch(application.SecondInstanceData{})
	if shown != 1 {
		t.Error("the first window is not shown")
	}
	if singleInstance("linux", func() {}) != nil {
		t.Error("on Linux the app would not start without a session bus")
	}
}
