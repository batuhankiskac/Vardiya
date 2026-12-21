package qualityscan

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The kept job left its own board, but the copy merged into it is still listed
// elsewhere: it stays open and must not be flagged (and hidden) as unseen.
func TestBughuntR9BKeptJobWithLiveCopyIsNotStale(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SyncCompanies(ctx, []model.Company{{Slug: "acme", Name: "Acme", ATS: model.ATSLever, Board: "acme"}, {Slug: "acme-tr", Name: "Acme", ATS: model.ATSGreenhouse, Board: "acmetr"}}); err != nil {
		t.Fatal(err)
	}
	day := func(d int) string { return model.FormatTime(time.Date(2026, 12, d, 10, 0, 0, 0, time.UTC)) }
	fetch := func(slug, src string, d int, listed bool) {
		var js []model.Job
		if listed {
			js = []model.Job{job(slug, "Acme", "Go Intern", src)}
		}
		if _, err := st.ApplyFetch(ctx, slug, day(d), js); err != nil {
			t.Fatal(err)
		}
		if err := st.RecordFetch(ctx, slug, store.FetchRecord{StartedAt: day(d)}); err != nil {
			t.Fatal(err)
		}
	}
	fetch("acme", "lever", 10, true)
	fetch("acme-tr", "greenhouse", 10, true)
	if err := st.MergeJobs(ctx, 2, 1, day(10)); err != nil {
		t.Fatal(err)
	}
	fetch("acme", "lever", 12, false)
	fetch("acme-tr", "greenhouse", 12, true)
	if _, err := Run(ctx, st, time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	j, _ := st.GetJob(ctx, 1)
	if j.Closed {
		t.Fatal("setup: the kept job must be open")
	}
	list, _ := st.ListJobs(ctx, model.JobFilter{HideClosed: true, HideStale: true}, model.Page{})
	if list.Total != 1 {
		t.Fatalf("a posting listed today is hidden: flags %+v, inbox total %d, want 1", j.Flags, list.Total)
	}
}
