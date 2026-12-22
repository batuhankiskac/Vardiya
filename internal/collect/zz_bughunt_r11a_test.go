package collect

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// "Fetch all" is running and this board waits in the queue when the user
// changes its keyword filter.
func TestBughuntR11AFilterChangedWhileQueued(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SyncCompanies(ctx, []model.Company{{Slug: "aaa", Name: "Aaa", ATS: model.ATSAshby, Board: "aaa"},
		{Slug: "ornek", Name: "Ornek", ATS: model.ATSLever, Board: "ornek"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetCompanyConfig(ctx, "ornek", []string{"accountant"}, nil); err != nil {
		t.Fatal(err)
	}
	first := &r10bSource{bhSource: bhSource{ats: model.ATSAshby}}
	first.during = func() {
		if err := st.SetCompanyConfig(ctx, "ornek", []string{"nurse"}, nil); err != nil {
			t.Error(err)
		}
	}
	board := &bhSource{ats: model.ATSLever, etag: true, jobs: []sources.RawJob{
		{SourceID: "1", Title: "Accountant", URL: "https://example.com/1"},
		{SourceID: "2", Title: "Nurse", URL: "https://example.com/2"}}}
	c := New(st, sources.Registry{model.ATSAshby: first, model.ATSLever: board}, Options{Client: bhDoer{}, Workers: 1})
	for range 3 {
		if _, err := c.FetchAll(ctx); err != nil {
			t.Fatal(err)
		}
	}
	l, _ := st.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{Limit: 5})
	if len(l.Items) != 1 || l.Items[0].Title != "Nurse" {
		t.Errorf("filter is \"nurse\", open jobs after three fetches: %d, first %q", len(l.Items), l.Items[0].Title)
	}
}

// A feed posting of a company whose own board is in the list: following it must
// cover the board too (alignEmployerKeys treats them as one employer).
func TestBughuntR11AFollowFeedJobOfBoardCompany(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SyncCompanies(ctx, []model.Company{{Slug: "dreamgames", Name: "Dream Games", ATS: model.ATSLever, Board: "dreamgames"},
		{Slug: "kariyer", Name: "Kariyer.net", ATS: model.ATSKariyer, Board: "kariyer"}}); err != nil {
		t.Fatal(err)
	}
	c := New(st, sources.Registry{
		model.ATSLever:   &bhSource{ats: model.ATSLever, jobs: []sources.RawJob{{SourceID: "1", Title: "Game Artist", URL: "https://jobs.lever.co/dreamgames/1"}}},
		model.ATSKariyer: &bhSource{ats: model.ATSKariyer, jobs: []sources.RawJob{{SourceID: "9", Title: "Accountant", Company: "Dream Games", URL: "https://kariyer.net/9"}}},
	}, Options{Client: bhDoer{}})
	bhFetch(t, c, "kariyer")
	l, _ := st.ListJobs(ctx, model.JobFilter{}, model.Page{Limit: 5})
	j, _ := st.GetJob(ctx, l.Items[0].ID)
	if err := st.AddWatchedCompany(ctx, j.EmployerSlug, j.Company); err != nil {
		t.Fatal(err)
	}
	bhFetch(t, c, "dreamgames")
	ws, _ := st.ListWatchedCompanies(ctx)
	if ws[0].OpenJobs != 2 {
		t.Errorf("following %q (slug %q): %d open jobs, want 2; the posting on its own board is not covered", ws[0].Name, ws[0].Slug, ws[0].OpenJobs)
	}
}

// The title states a contract; the board's "full-time" is about the hours.
func TestBughuntR11AContractInTitle(t *testing.T) {
	for _, title := range []string{"Software Engineer, Contract", "Software Engineer (6 month contract)", "Software Engineer (Contract, 6 months)", "Sales Rep - Contract, Remote"} {
		if got := ClassifyEmployment(title, model.EmploymentFullTime); got != model.EmploymentContract {
			t.Errorf("%q with board type full_time = %q, want contract", title, got)
		}
	}
}
