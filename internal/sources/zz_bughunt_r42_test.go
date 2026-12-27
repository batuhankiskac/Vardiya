package sources

import "testing"

func TestR42HNUs(t *testing.T) {
	for s, want := range map[string]string{"Acme | Senior Engineer | Come build with us | Full-time": "", "Acme | Engineer | Join us!": "", "Acme | Engineer | US": "US", "Acme | Engineer | Remote (EU)": "Remote (EU)"} {
		if j, _ := ParseHNComment(hnItem{ID: 1, Text: s}); j.LocationText != want {
			t.Errorf("%q: location %q, want %q", s, j.LocationText, want)
		}
	}
}
