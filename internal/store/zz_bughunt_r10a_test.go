package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r10aJob(sid, title, city string) model.Job {
	return model.Job{CanonicalKey: "acme|" + title + "|" + city, Source: model.ATSLever, SourceID: sid, URL: "https://x.example/" + sid,
		Title: title, Company: "Acme", CompanySlug: "acme", City: city, LocationText: city, DescriptionText: title + " role"}
}

func r10aFetch(t *testing.T, st *Store, at string, jobs ...model.Job) {
	t.Helper()
	if _, err := st.ApplyFetch(context.Background(), "acme", at, jobs); err != nil {
		t.Fatal(err)
	}
}

// Greenhouse-style: the internship posting is reused for a full-time job.
func TestBughuntR10ARetitleKeepsOldExtraction(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	a := r10aJob("1", "Software Engineer Intern", "istanbul")
	a.EmploymentType, a.Seniority = model.EmploymentInternship, "intern"
	r10aFetch(t, st, "2026-12-16T10:00:00Z", a)
	if err := st.ApplyExtraction(ctx, 1, Patch{EmploymentType: model.EmploymentInternship, Seniority: "intern", Summary: "Internship for students"}, "2026-12-16T11:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveMatch(ctx, 1, MatchRecord{Status: model.MatchRanked, Score: 90, At: "2026-12-16T11:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	b := r10aJob("1", "Senior Software Engineer", "istanbul")
	b.EmploymentType, b.Seniority = model.EmploymentFullTime, "senior"
	r10aFetch(t, st, "2026-12-17T10:00:00Z", b)
	l, err := st.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{})
	if err != nil || len(l.Items) != 1 {
		t.Fatal(err, l.Total)
	}
	j, _ := st.GetJob(ctx, l.Items[0].ID)
	if j.EmploymentType != model.EmploymentFullTime || j.Seniority != "senior" {
		t.Errorf("%q is shown as %s / %s", j.Title, j.EmploymentType, j.Seniority)
	}
	if j.ExtractionStatus == model.ExtractionDone {
		t.Errorf("%q keeps the extraction of the old posting (summary %q), nothing extracts it again", j.Title, j.Summary)
	}
	if ids, _, _ := st.UnscoredIDs(ctx, false, 10); len(ids) != 1 {
		t.Errorf("%q keeps the score %v of the old posting and is not scored again", j.Title, j.MatchScore)
	}
}

func TestBughuntR10ARelocatedPostingKeepsCity(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	r10aFetch(t, st, "2026-12-16T10:00:00Z", r10aJob("1", "Go Developer", "istanbul"))
	b := r10aJob("1", "Go Developer", "")
	b.LocationText, b.Country = "Remote, Germany", "DE"
	r10aFetch(t, st, "2026-12-17T10:00:00Z", b)
	l, _ := st.ListJobs(ctx, model.JobFilter{HideClosed: true, Places: []string{"İstanbul"}}, model.Page{})
	if l.Total != 0 {
		t.Errorf("a posting moved to %q is still listed under İstanbul (city %q, country %q)", l.Items[0].LocationText, l.Items[0].City, l.Items[0].Country)
	}
}

// The board reposted the job under a new id before it edited the title.
func TestBughuntR10ARetitleAfterRepost(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	r10aFetch(t, st, "2026-12-14T10:00:00Z", r10aJob("1", "Go Developer", "istanbul"))
	r10aFetch(t, st, "2026-12-15T10:00:00Z", r10aJob("2", "Go Developer", "istanbul"))
	if err := st.SetUserState(ctx, 1, model.StateApplied); err != nil {
		t.Fatal(err)
	}
	r10aFetch(t, st, "2026-12-16T10:00:00Z", r10aJob("2", "Go Developer (Backend)", "istanbul"))
	if j, _ := st.GetJob(ctx, 1); j.Closed {
		t.Error("the applied job is closed although its posting 2 is online under a new title")
	}
}
