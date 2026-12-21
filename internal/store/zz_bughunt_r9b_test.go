package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r9bStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func r9bJob(src model.ATS, slug, sid, title string) model.Job {
	return model.Job{CanonicalKey: slug + "|" + title + "|istanbul", Source: src, SourceID: sid, URL: "https://x.example/" + slug + "/" + sid,
		Title: title, Company: "Acme", CompanySlug: slug, City: "İstanbul", DescriptionText: "Go backend role"}
}

// A saved duplicate that was merged away is hidden everywhere; the tracker
// must not show it as a second card (nor remind of its deadline twice).
func TestBughuntR9BMergedStillOnTracker(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	a := r9bJob(model.ATSLever, "acme", "1", "Go Intern")
	b := r9bJob(model.ATSYouthall, "acme-teknoloji", "2", "Go Intern")
	a.DeadlineAt, b.DeadlineAt = "2027-01-10T20:59:59Z", "2027-01-10T20:59:59Z"
	ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, ids[1], model.StateSaved); err != nil {
		t.Fatal(err)
	}
	if err := st.MergeJobs(ctx, ids[1], ids[0], "2026-12-16T12:00:00Z"); err != nil {
		t.Fatal(err)
	}
	list, err := st.ListTracked(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != ids[0] {
		t.Fatalf("tracker shows %d cards %+v, want only the kept job %d", len(list), list, ids[0])
	}
}

// The employer edits the title of a posting the user applied to. It is still
// the same posting (same board id and URL).
func TestBughuntR9BRetitledPostingKeepsState(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{r9bJob(model.ATSLever, "acme", "1", "Backend Engineer")}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, 1, model.StateApplied); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-17T10:00:00Z", []model.Job{r9bJob(model.ATSLever, "acme", "1", "Backend Engineer (Go)")}); err != nil {
		t.Fatal(err)
	}
	j, err := st.GetJob(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	inbox, _ := st.ListJobs(ctx, model.JobFilter{States: []model.UserState{model.StateNew}, HideClosed: true}, model.Page{})
	if j.Closed || inbox.Total != 0 {
		t.Fatalf("applied job closed=%v postings=%d although the posting is online; inbox lists it as %d new job(s)", j.Closed, len(j.Postings), inbox.Total)
	}
}

// UpsertJobs (Youthall, feeds, e-mail) brings a merged copy back online: the
// kept job stands for it and must reopen, as it does in ApplyFetch.
func TestBughuntR9BRelistedCopyReopensKeptJob(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	kept := r9bJob(model.ATSLever, "acme", "1", "Go Intern")
	dup := r9bJob(model.ATSYouthall, "acme-teknoloji", "2", "Go Intern")
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{kept}); err != nil {
		t.Fatal(err)
	}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{dup})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.MergeJobs(ctx, ids[0], 1, "2026-12-16T12:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := st.CloseJobByURL(ctx, "youthall", dup.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-17T10:00:00Z", nil); err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(ctx, 1); !j.Closed {
		t.Fatal("setup: every posting is gone, the kept job must be closed")
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-18T10:00:00Z", []model.Job{dup}); err != nil {
		t.Fatal(err)
	}
	list, _ := st.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{})
	if list.Total != 1 {
		t.Fatalf("the posting is online again on Youthall but the inbox shows %d open jobs, want the kept job", list.Total)
	}
}

// Merging an open copy into a closed job must leave the pair visible.
func TestBughuntR9BMergeOpenIntoClosed(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	kept := r9bJob(model.ATSLever, "acme", "1", "Go Intern")
	dup := r9bJob(model.ATSYouthall, "acme-teknoloji", "2", "Go Intern")
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{kept}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-17T10:00:00Z", nil); err != nil {
		t.Fatal(err)
	}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-17T10:00:00Z", []model.Job{dup})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.MergeJobs(ctx, ids[0], 1, "2026-12-17T12:00:00Z"); err != nil {
		t.Fatal(err)
	}
	list, _ := st.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{})
	if list.Total != 1 {
		t.Fatalf("an online posting disappeared from the inbox: %d open jobs, want 1", list.Total)
	}
}
