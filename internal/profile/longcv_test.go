package profile

import (
	"context"
	"strings"
	"testing"
)

// The user is told when the end of a long CV was not read (PR-1).
func TestLongCVSaysHowMuchWasRead(t *testing.T) {
	for _, c := range []struct{ pad, want int }{{0, 0}, {maxCVChars, maxCVChars}} {
		prop, err := ProposeFromCV(context.Background(), fakeRunner{cvAnswer}, &Profile{}, cvText+strings.Repeat("ş", c.pad))
		if err != nil {
			t.Fatal(err)
		}
		if prop.ReadChars != c.want {
			t.Errorf("pad %d: ReadChars = %d, want %d", c.pad, prop.ReadChars, c.want)
		}
	}
}
