package autopilot

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
)

type r34cStopped struct{}

func (r34cStopped) RunExclusive(context.Context, match.RunRequest) (match.Result, error) {
	return match.Result{}, context.Canceled
}

// A profile with one term ("Garson") can never have two hits in the text.
func TestBughuntR34COneTermProfile(t *testing.T) {
	one := map[string]bool{}
	for _, w := range match.Tokens("Garson") {
		one[w] = true
	}
	two := map[string]bool{"kasa": true}
	for w := range one {
		two[w] = true
	}
	j := model.Job{Title: "Servis Elemanı", DescriptionText: "Restoranımıza deneyimli garson arıyoruz."}
	if _, ok := KeywordScore(one, j); !ok {
		t.Error("the only term of the profile is in the text, but the posting was dropped")
	}
	if _, ok := KeywordScore(one, model.Job{Title: "Muhasebeci", DescriptionText: "Fatura takibi"}); ok {
		t.Error("a posting without any term passed")
	}
	if _, ok := KeywordScore(two, j); ok {
		t.Error("one of two terms in the text only is not enough")
	}
}

// An older profile excluded the job; the user stopped the run that would have
// judged it with the new one.
func TestBughuntR34COldFilterResult(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:1]...)
	e.mustRun("fetch")
	id := e.ids["Backend Developer Intern"]
	e.ext.complete(t, id)
	if _, err := e.st.DB().Exec(`UPDATE jobs SET match_status='filtered_out', match_profile='old' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	e.run.Match = r34cStopped{}
	_, _ = e.run.Run(ctx, "tick")
	if s := e.stage("Backend Developer Intern"); s != StageReady {
		t.Errorf("stage %q after a stopped run, want ready", s)
	}
}

// The notification of a run at night waits for the end of the quiet hours.
func TestBughuntR34CQuietHours(t *testing.T) {
	e := newEnv(t)
	quiet := true
	e.run.Quiet = func() bool { return quiet }
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:1]...)
	e.mustRun("fetch")
	e.ext.complete(t, e.ids["Backend Developer Intern"])
	e.mustRun("tick")
	if s := e.stage("Backend Developer Intern"); s != StageRanked || len(e.sent) != 0 {
		t.Fatalf("in quiet hours: stage %q, sent %q", s, e.sent)
	}
	quiet = false
	if !e.run.HasWork(ctx) {
		t.Fatal("nothing left to do, the notification is lost")
	}
	e.mustRun("tick")
	e.mustRun("tick")
	if len(e.sent) != 1 {
		t.Errorf("after quiet hours: sent %q, want one", e.sent)
	}
}
