package i18n

import "testing"

func TestBughuntR31MOnePage(t *testing.T) {
	for key, want := range map[string]string{"apply.ats.pages": "1 page", "apply.ats.skillCount": "1 skill"} {
		if got := TN("en", key, 1, 1); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}
