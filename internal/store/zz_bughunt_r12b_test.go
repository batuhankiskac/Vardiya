package store

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/quality"
)

// The class years the user corrected by hand are lost when the employer edits
// the title, and the kept pin stops every later extraction from filling them.
func TestBughuntR12BRetitleKeepsPinnedRequirement(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	a := r11dJob(model.ATSGreenhouse, "acme", "1", "acme|intern|izmir", "Intern")
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-10T00:00:00Z", []model.Job{a}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserField(ctx, 1, "class_years", "3-4"); err != nil {
		t.Fatal(err)
	}
	b := r11dJob(model.ATSGreenhouse, "acme", "1", "acme|summer intern|izmir", "Summer Intern")
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-11T00:00:00Z", []model.Job{b}); err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyExtraction(ctx, 1, Patch{Requirements: model.Requirements{ClassYears: "2"}}, "2026-12-11T01:00:00Z"); err != nil {
		t.Fatal(err)
	}
	j, _ := st.GetJob(ctx, 1)
	if j.Requirements.ClassYears != "3-4" {
		t.Errorf("class years = %q (source %q), want the user's 3-4", j.Requirements.ClassYears, j.FieldSrc["class_years"])
	}
}

// A job first seen on a feed and then taken over by the employer's own board:
// while that board answers 304 the job is flagged "not seen any more".
func TestBughuntR12BNotModifiedBoardIsNotStale(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	if err := st.SyncCompanies(ctx, []model.Company{{Slug: "acme", Name: "Acme", ATS: model.ATSGreenhouse, Board: "acme"},
		{Slug: "remotive", Name: "Remotive", ATS: model.ATSRemotive, Board: "x"}}); err != nil {
		t.Fatal(err)
	}
	at := func(d int) string { return model.FormatTime(time.Date(2026, 12, 1+d, 0, 0, 0, 0, time.UTC)) }
	if _, _, err := st.UpsertJobs(ctx, at(0), []model.Job{r11dJob(model.ATSRemotive, "remotive", "9", "acme|cook|izmir", "Cook")}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ApplyFetch(ctx, "acme", at(1), []model.Job{r11dJob(model.ATSGreenhouse, "acme", "1", "acme|cook|izmir", "Cook")}); err != nil {
		t.Fatal(err)
	}
	for d := 2; d < 20; d++ {
		if err := st.TouchCompany(ctx, "acme", at(d)); err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"acme", "remotive"} {
			if err := st.RecordFetch(ctx, s, FetchRecord{StartedAt: at(d)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	js, err := st.QualityJobs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range quality.Assess(js[0], time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)) {
		if f.Code == quality.CodeStale {
			t.Errorf("flagged %s (last seen %s) though the board listed it today", f.Detail, js[0].LastSeenAt)
		}
	}
}

// An opening published twice under one title is one job with two postings.
// When the employer renames both, the applied job closes and a new one appears.
func TestBughuntR12BRetitledDoublePosting(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	two := func(key, title string) model.Job {
		j := r11dJob(model.ATSGreenhouse, "acme", "1", key, title)
		j.Postings = []model.Posting{{Source: j.Source, SourceID: "1", URL: j.URL}, {Source: j.Source, SourceID: "2", URL: "https://acme/2"}}
		return j
	}
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-10T00:00:00Z", []model.Job{two("acme|cook|izmir", "Cook")}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, 1, model.StateApplied); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-11T00:00:00Z", []model.Job{two("acme|line cook|izmir", "Line Cook")}); err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(ctx, 1); j.Closed || j.Title != "Line Cook" {
		l, _ := st.ListJobs(ctx, model.JobFilter{}, model.Page{})
		t.Errorf("applied job: title %q, closed %v; %d jobs instead of 1", j.Title, j.Closed, l.Total)
	}
}

// Merge A into B, B into C, then undo B: B's own posting is gone, but it comes
// back as an open job.
func TestBughuntR12BUnmergedCopyIsClosed(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for i, s := range []string{"a", "b", "c"} {
		_, err := st.ApplyFetch(ctx, s, "2026-12-10T00:00:00Z", []model.Job{r11dJob(model.ATSLever, s, string(rune('1'+i)), s+"|cook|izmir", "Cook")})
		must(err)
	}
	must(st.MergeJobs(ctx, 1, 2, "2026-12-10T01:00:00Z"))
	_, err := st.ApplyFetch(ctx, "b", "2026-12-11T00:00:00Z", nil)
	must(err)
	must(st.MergeJobs(ctx, 2, 3, "2026-12-11T01:00:00Z"))
	must(st.UnmergeJob(ctx, 2))
	if j, _ := st.GetJob(ctx, 2); !j.Closed {
		t.Error("job 2 is shown as open; no board lists it")
	}
}
