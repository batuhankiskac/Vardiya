package winstate

import "testing"

func TestParseRejectsGarbageAndTinySizes(t *testing.T) {
	for _, raw := range []string{"", "{", `{"w":100,"h":100}`, `{"w":1000,"h":100}`} {
		if _, ok := Parse(raw); ok {
			t.Errorf("Parse(%q) accepted", raw)
		}
	}
	in := State{Width: 1400, Height: 900, X: 50, Y: 40, Maximised: true}
	out, ok := Parse(in.Encode())
	if !ok || out != in {
		t.Fatalf("round trip = %+v, %v", out, ok)
	}
}

func TestFit(t *testing.T) {
	main := Rect{0, 0, 1920, 1080}
	side := Rect{1920, 0, 1280, 1024}
	st := State{Width: 1280, Height: 800, X: 2000, Y: 100}
	if f, ok := st.Fit([]Rect{main, side}); !ok || f != st {
		t.Fatalf("on second screen: %+v %v", f, ok)
	}
	// Second monitor unplugged: position is dropped, not clamped off-screen.
	if _, ok := st.Fit([]Rect{main}); ok {
		t.Fatal("off-screen position accepted")
	}
	// Window larger than the screen it is on shrinks to it.
	big := State{Width: 3000, Height: 2000, X: 0, Y: 0}
	if f, ok := big.Fit([]Rect{main}); !ok || f.Width != 1920 || f.Height != 1080 {
		t.Fatalf("big = %+v %v", f, ok)
	}
	if _, ok := st.Fit(nil); ok {
		t.Fatal("no screens must not report a valid position")
	}
}
