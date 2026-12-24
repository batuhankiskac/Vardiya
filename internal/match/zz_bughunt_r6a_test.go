package match

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR6AForceKeepsScores(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.eng.Workers = 1
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:3], Selected: true}); err != nil {
		t.Fatal(err)
	}
	n := func() (k int) {
		for i := range 3 {
			if e.job(t, i).MatchStatus == model.MatchRanked {
				k++
			}
		}
		return
	}
	before := n()
	for _, c := range []string{llm.ClassBulk, llm.ClassQuality} {
		_ = e.st.SetSetting(ctx, model.SettingRoutingKey(c), "")
	}
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:3], Selected: true, Force: true}); err != nil {
		t.Fatal(err)
	}
	if after := n(); after < before-1 {
		t.Errorf("ranked before=%d after=%d", before, after)
	}
}

func TestBughuntR6AGradWindow(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	for req, want := range map[string]verdict{
		"Graduating after December 2025 and by June 2027":      fail,
		"2026'dan sonra, en geç 2027 mezunu":                   fail,
		"Mezuniyeti Haziran 2026 sonrası ve Eylül 2027 öncesi": fail,
		"2027 and later": pass, "2027 ve sonrasında mezun olacak": pass,
	} {
		if v, d := checkGraduation(bhStudent(), model.Job{Requirements: model.Requirements{GraduationWindow: req}}, now); v != want {
			t.Errorf("%q: verdict %v (%s), want %v", req, v, d, want)
		}
	}
}
