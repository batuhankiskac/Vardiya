package autopilot

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// "Bugün" and the digest offer jobs "to apply to": one whose deadline has passed
// since it was scored is none.
func TestR54CPassedDeadlineIsNoNewMatch(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC().Truncate(time.Second)
	day := func(d int) string { return model.FormatTime(model.EndOfDay(now.AddDate(0, 0, d))) }
	var jobs []model.Job
	for title, dl := range map[string]string{"open": day(5), "passed": day(-2), "undated": ""} {
		jobs = append(jobs, model.Job{CanonicalKey: "acme|" + title + "|x", Source: model.ATSLever, SourceID: title, URL: "https://x.example/" + title,
			Title: title, Company: "Acme", CompanySlug: "acme", DeadlineAt: dl})
	}
	if _, err := st.ApplyFetch(ctx, "acme", model.FormatTime(now.AddDate(0, 0, -4)), jobs); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE jobs SET match_status = 'ranked', match_score = 90`); err != nil {
		t.Fatal(err)
	}
	td, err := BuildToday(ctx, st, nil, Status{Threshold: 60}, now)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range td.Matches {
		got = append(got, m.Title)
	}
	slices.Sort(got)
	if !slices.Contains(got, "open") || !slices.Contains(got, "undated") { // control
		t.Fatalf("matches %v: an open and an undated job must be listed", got)
	}
	if slices.Contains(got, "passed") || td.MatchTotal != 2 {
		t.Errorf("Bugün: matches %v, total %d; the deadline of \"passed\" was two days ago", got, td.MatchTotal)
	}
	d, err := BuildDigest(ctx, st, 60, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range d.TopMatches {
		if m.Title == "passed" {
			t.Error("digest: a job whose deadline has passed is among the best matches")
		}
	}
}

// A next step without a time (left at 00:00) is a date only: so say the tracker,
// the calendar file and the reminders.
func TestR54CDigestInventsNoTime(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	y, m, dd := time.Now().In(Zone).Date()
	now := time.Date(y, m, dd, 9, 0, 0, 0, Zone)
	var jobs []model.Job
	for i := range 2 {
		jobs = append(jobs, model.Job{CanonicalKey: fmt.Sprint("acme|", i, "|x"), Source: model.ATSLever, SourceID: fmt.Sprint(i), URL: "https://x.example/", Title: fmt.Sprint("Job ", i), Company: "Acme", CompanySlug: "acme"})
	}
	if _, err := st.ApplyFetch(ctx, "acme", model.FormatTime(now), jobs); err != nil {
		t.Fatal(err)
	}
	next := now.AddDate(0, 0, 3)
	ny, nm, nd := next.Date()
	for i, u := range []model.TrackingUpdate{
		{NextAction: "Interview", NextActionAt: model.FormatTime(time.Date(ny, nm, nd, 14, 30, 0, 0, Zone))},
		{NextAction: "Call HR", NextActionAt: model.FormatTime(time.Date(ny, nm, nd, 0, 0, 0, 0, Zone))},
	} {
		if err := st.SetUserState(ctx, int64(i+1), model.StateSaved); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveTracking(ctx, int64(i+1), u); err != nil {
			t.Fatal(err)
		}
	}
	d, err := BuildDigest(ctx, st, 60, now)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"markdown": d.Markdown(), "html": d.HTML()} {
		if !strings.Contains(text, next.Format("02.01.2006")+" 14:30") { // control
			t.Fatalf("%s: the time of the interview is missing", name)
		}
		if midnight := next.Format("02.01.2006") + " 00:00"; strings.Contains(text, midnight) {
			t.Errorf("%s: a next step without a time is shown at %s", name, midnight)
		}
	}
}
