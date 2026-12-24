package procutil

import "testing"

// With a space in the user name, "show in folder" quoted the whole argument
// ("/select,C:\Users\Ad Soyad\..."), which Explorer does not read as a path.
func TestBughuntR37DSelectQuotesOnlyThePath(t *testing.T) {
	for path, want := range map[string]string{
		`C:\Users\Ad Soyad\Vardiya\cv.pdf`: `explorer.exe /select,"C:\Users\Ad Soyad\Vardiya\cv.pdf"`,
		`C:\Users\Deniz\Vardiya\cv.pdf`:    `explorer.exe /select,"C:\Users\Deniz\Vardiya\cv.pdf"`,
	} {
		if got := selectLine(path); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}
