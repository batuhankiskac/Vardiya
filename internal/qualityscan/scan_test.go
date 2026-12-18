package qualityscan

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func job(slug, company, title, source string) model.Job {
	return model.Job{
		CanonicalKey: slug + "|" + title, Source: model.ATS(source), SourceID: slug + title, URL: "https://x.example/" + slug + title,
		Title: title, Company: company, CompanySlug: slug, City: "istanbul", Remote: model.RemoteUnknown,
		EmploymentType: model.EmploymentInternship, DescriptionText: "d",
	}
}

func TestScanFlagsFilterAndMerge(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	scam := job("scam", "Scam Ltd", "Intern", "lever")
	scam.DescriptionText = "Kayıt ücreti yatırmanız gerekir."
	a := job("acme", "Acme", "Software Engineer Intern", "greenhouse")
	b := job("email-acme", "Acme", "Software Engineer Intern", "email:linkedin")
	b.CanonicalKey = "email-acme|software engineer intern|istanbul"
	ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{scam, a, b})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(ctx, st, time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if res.Counts["suspicious"] != 1 || res.Counts["duplicate"] != 2 {
		t.Fatalf("counts = %v", res.Counts)
	}

	list, err := st.ListJobs(ctx, model.JobFilter{}, model.Page{})
	if err != nil || list.Total != 3 {
		t.Fatalf("list: %d %v", list.Total, err)
	}
	flagged := map[int64][]string{}
	for _, it := range list.Items {
		flagged[it.ID] = it.Flags
	}
	if len(flagged[ids[0]]) != 1 || flagged[ids[0]][0] != "suspicious" {
		t.Errorf("scam row flags = %v", flagged[ids[0]])
	}
	hidden, _ := st.ListJobs(ctx, model.JobFilter{HideSuspicious: true}, model.Page{})
	if hidden.Total != 2 {
		t.Errorf("hide suspicious: total %d, want 2", hidden.Total)
	}

	info, err := st.Duplicates(ctx, ids[1])
	if err != nil || len(info.Others) != 1 || info.Others[0].ID != ids[2] {
		t.Fatalf("duplicates = %+v %v", info, err)
	}
	if err := st.MergeJobs(ctx, ids[2], ids[1], "2026-12-16T12:00:00Z"); err != nil {
		t.Fatal(err)
	}
	merged, _ := st.ListJobs(ctx, model.JobFilter{}, model.Page{})
	if merged.Total != 2 {
		t.Errorf("after merge total = %d, want 2", merged.Total)
	}
	j, err := st.GetJob(ctx, ids[1])
	if err != nil || len(j.Postings) != 2 {
		t.Fatalf("kept job postings = %d err=%v, want 2 (own + merged)", len(j.Postings), err)
	}
	if info, _ := st.Duplicates(ctx, ids[1]); len(info.Merged) != 1 {
		t.Errorf("merged list = %+v", info)
	}
	if err := st.MergeJobs(ctx, ids[1], ids[1], "x"); err == nil {
		t.Error("self merge accepted")
	}
	// A scan after the merge drops the duplicate flag of the kept job.
	if _, err := Run(ctx, st, time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(ctx, ids[1]); len(j.Flags) != 0 {
		t.Errorf("flags after merge = %+v", j.Flags)
	}
	if err := st.UnmergeJob(ctx, ids[2]); err != nil {
		t.Fatal(err)
	}
	if again, _ := st.ListJobs(ctx, model.JobFilter{}, model.Page{}); again.Total != 3 {
		t.Errorf("after unmerge total = %d", again.Total)
	}
}

func TestScanAutoClosesOldUntouchedStaleJobs(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	old := job("acme", "Acme", "Old Intern", "lever")
	old.CanonicalKey = "acme|old intern|istanbul"
	old.PostedAt = model.FormatTime(now.Add(-90 * 24 * time.Hour))
	recent := job("beta", "Beta", "Recent Intern", "lever")
	recent.CanonicalKey = "beta|recent intern|istanbul"
	recent.PostedAt = model.FormatTime(now.Add(-30 * 24 * time.Hour))
	unknown := job("gamma", "Gamma", "Undated Intern", "lever")
	unknown.CanonicalKey = "gamma|undated intern|istanbul"
	ids, _, err := st.UpsertJobs(ctx, model.FormatTime(now.Add(-24*time.Hour)), []model.Job{old, recent, unknown})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(ctx, st, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Counts["stale"] != 1 || res.Closed != 1 {
		t.Fatalf("result = %+v, want stale 1 and closed 1", res)
	}
	oldJob, err := st.GetJob(ctx, ids[0])
	if err != nil || !oldJob.Closed {
		t.Fatalf("old job closed = %v, err=%v", oldJob.Closed, err)
	}
	for _, id := range ids[1:] {
		j, err := st.GetJob(ctx, id)
		if err != nil || j.Closed {
			t.Errorf("job %d closed = %v, err=%v; want open", id, j.Closed, err)
		}
	}
	// The closed job is still reachable when the user turns off hideClosed.
	all, err := st.ListJobs(ctx, model.JobFilter{}, model.Page{})
	if err != nil || all.Total != 3 {
		t.Fatalf("list all = %d, %v", all.Total, err)
	}
	openOnly, err := st.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{})
	if err != nil || openOnly.Total != 2 {
		t.Fatalf("hide closed = %d, %v", openOnly.Total, err)
	}
	hideStale, err := st.ListJobs(ctx, model.JobFilter{HideStale: true}, model.Page{})
	if err != nil || hideStale.Total != 2 {
		t.Fatalf("hide stale = %d, %v", hideStale.Total, err)
	}
}
