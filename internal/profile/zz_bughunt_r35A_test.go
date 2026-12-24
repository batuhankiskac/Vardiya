package profile

import (
	"testing"
	"time"
)

// From round 34: jobs side by side counted twice and a contract counted up to its
// end in the future, so a new graduate lost the programmes and junior levels.
func TestBughuntR35AWorkMonthsAreWorkedOnce(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	job := func(typ, start, end string) Experience {
		return Experience{Company: "Örnek", Type: typ, Start: start, End: end}
	}
	for name, c := range map[string]struct {
		exp  []Experience
		want string
	}{
		"two side by side":    {[]Experience{job("freelance", "2025-06", "2026-08"), job("", "2025-06", "2026-08")}, StageNewGrad},
		"contract runs on":    {[]Experience{job("", "2026-10", "2028-12")}, StageNewGrad},
		"not started":         {[]Experience{job("", "2027-02", "")}, StageNewGrad},
		"two years, overlaps": {[]Experience{job("freelance", "2024-01", "2025-06"), job("", "2025-01", "2026-02")}, StageExperienced},
		"two years, gap":      {[]Experience{job("", "2020-01", "2021-01"), job("", "2024-01", "2025-01")}, StageExperienced},
		"23 months":           {[]Experience{job("", "2025-01", "")}, StageNewGrad},
	} {
		if got := (&Profile{Experience: c.exp}).Stage(now); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}
