package autopilot

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// seedWeek builds a small week: two ranked jobs (one saved, one hidden), an
// application that got an interview, a deadline and a closed saved posting.
func seedWeek(t *testing.T, now time.Time) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	seen := model.FormatTime(now.Add(-2 * time.Hour))
	mk := func(title, company string) model.Job {
		j := mkJob(title, company, "İstanbul", model.EmploymentInternship, "software", "Go backend stajı için açıklama metni yeterince uzun.")
		j.URL = "https://example.com/" + title
		return j
	}
	ids, _, err := st.UpsertJobs(ctx, seen, []model.Job{
		mk("Go Intern", "Acme"), mk("Python Intern", "Beta"), mk("Hidden Intern", "Hid"),
		mk("Applied Intern", "Gamma"), mk("Closed Saved", "Delta"), mk("Low Score", "Low"),
	})
	if err != nil {
		t.Fatal(err)
	}
	rank := func(id int64, score float64, verdict string) {
		rec := store.MatchRecord{Status: model.MatchRanked, Score: score, Reasons: model.MatchReasons{Verdict: verdict}, At: model.FormatTime(now)}
		if err := st.SaveMatch(ctx, id, rec); err != nil {
			t.Fatal(err)
		}
	}
	rank(ids[0], 88, "Go bilgisi birebir.")
	rank(ids[1], 71, "Python yeterli.")
	rank(ids[2], 95, "gizlenecek")
	rank(ids[5], 20, "düşük")
	if err := st.SetUserState(ctx, ids[2], model.StateHidden); err != nil {
		t.Fatal(err)
	}
	for _, s := range []model.UserState{model.StateSaved, model.StatePreparing, model.StateApplied, model.StateInterview} {
		if err := st.SetUserState(ctx, ids[3], s); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SetUserState(ctx, ids[4], model.StateSaved); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE jobs SET closed = 1, closed_at = last_seen_at WHERE id = ?`, ids[4]); err != nil {
		t.Fatal(err)
	}
	// A deadline tomorrow for a saved job, and a next action today.
	if err := st.SetUserState(ctx, ids[1], model.StateSaved); err != nil {
		t.Fatal(err)
	}
	err = st.SaveTracking(ctx, ids[1], model.TrackingUpdate{
		DeadlineAt: model.FormatTime(now.Add(30 * time.Hour)), NextAction: "Referans iste", NextActionAt: model.FormatTime(now.Add(2 * time.Hour))})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestDigestContent(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	st := seedWeek(t, now)
	d, err := BuildDigest(ctx, st, 60, now)
	if err != nil {
		t.Fatal(err)
	}
	// Top matches: above the threshold, hidden excluded, best first, saved included.
	if len(d.TopMatches) != 2 || d.TopMatches[0].Title != "Go Intern" || d.TopMatches[1].Title != "Python Intern" {
		t.Fatalf("top matches = %+v", d.TopMatches)
	}
	if d.NewJobs != 6 {
		t.Errorf("new jobs = %d", d.NewJobs)
	}
	if len(d.Applied) != 1 || d.Applied[0].Title != "Applied Intern" {
		t.Errorf("applied = %+v", d.Applied)
	}
	if len(d.Responses) != 1 || d.Responses[0].State != "interview" {
		t.Errorf("responses = %+v", d.Responses)
	}
	if d.Summary.Applied != 1 || d.Summary.Interviews != 1 {
		t.Errorf("summary = %+v", d.Summary)
	}
	if len(d.Upcoming) != 2 {
		t.Errorf("upcoming = %+v", d.Upcoming)
	}

	md := d.Markdown()
	for _, want := range []string{"# Vardiya haftalık özet", "**Acme · Go Intern** — 88 puan", "Go bilgisi birebir.",
		"https://example.com/Go Intern", "## Gönderilen başvurular", "Gamma · Applied Intern", "mülakat",
		"Referans iste", "Son başvuru"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "Hidden Intern") || strings.Contains(md, "Low Score") {
		t.Errorf("hidden or below-threshold job leaked:\n%s", md)
	}

	h := d.HTML()
	if !strings.Contains(h, "<h1>Vardiya haftalık özet</h1>") || !strings.Contains(h, "Acme · Go Intern") {
		t.Errorf("html = %s", h)
	}
	// Posting text is data: it must be escaped.
	d.TopMatches[0].Title = `<script>alert(1)</script>`
	if strings.Contains(d.HTML(), "<script>") {
		t.Error("html not escaped")
	}
}

func TestDigestEmptyWeek(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	d, err := BuildDigest(ctx, st, 60, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	md := d.Markdown()
	for _, want := range []string{"eşiği geçen yeni ilan yok", "başvuru gönderilmedi", "yanıt gelmedi", "kayıtlı tarih yok"} {
		if !strings.Contains(md, want) {
			t.Errorf("empty digest lacks %q", want)
		}
	}
}

func TestBuildToday(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	st := seedWeek(t, now)
	// The Python job was saved in seedWeek, so only the untriaged high match remains in the list.
	today, err := BuildToday(ctx, st, nil, Status{Threshold: 60}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(today.Matches) != 1 || today.Matches[0].Title != "Go Intern" || !today.Matches[0].Fresh || today.Matches[0].Verdict == "" {
		t.Errorf("matches = %+v", today.Matches)
	}
	if today.ProgramsAvailable || len(today.Programs) != 0 {
		t.Errorf("programs must stay empty until the programs lane exists: %+v", today.Programs)
	}
	if n := len(today.Deadlines.Today) + len(today.Deadlines.Week); n != 2 {
		t.Errorf("deadlines = %+v", today.Deadlines)
	}
	if today.Since.NewJobs != 6 || len(today.Since.BySource) != 1 || today.Since.BySource[0].Count != 6 {
		t.Errorf("since = %+v", today.Since)
	}
	if len(today.Since.ClosedSaved) != 1 || today.Since.ClosedSaved[0].Title != "Closed Saved" {
		t.Errorf("closed saved = %+v", today.Since.ClosedSaved)
	}
}
