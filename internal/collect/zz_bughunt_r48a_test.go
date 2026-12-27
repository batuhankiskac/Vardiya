package collect

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The user applied to an opening of a listed company and then adds a second
// board of the same company, which has an opening of the same name.
func TestBughuntR48SecondBoardTakesNoJobOfTheFirst(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.SyncCompanies(ctx, []model.Company{{Slug: "acme", Name: "Acme", ATS: model.ATSLever, Board: "acme"}}); err != nil {
		t.Fatal(err)
	}
	second := &fakeFeed{ats: model.ATSAshby, jobs: []sources.RawJob{
		{SourceID: "b1", URL: "https://jobs.ashbyhq.com/acme-labs/b1", Title: "Backend Engineer", LocationText: "Istanbul"},
		{SourceID: "b2", URL: "https://jobs.ashbyhq.com/acme-labs/b2", Title: "Nurse", LocationText: "Istanbul"}}}
	reg := sources.Registry{
		model.ATSLever: &fakeFeed{ats: model.ATSLever, jobs: []sources.RawJob{{SourceID: "a1", URL: "https://jobs.lever.co/acme/a1",
			Title: "Backend Engineer", LocationText: "Istanbul"}}},
		model.ATSAshby: second,
	}
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	c := New(st, reg, Options{Client: http.DefaultClient, Now: func() time.Time { return now }})
	fetch := func(slug string) {
		t.Helper()
		now = now.Add(time.Hour)
		if p, err := c.FetchCompanies(ctx, slug); err != nil || p.Failed != 0 {
			t.Fatalf("%+v %v", p, err)
		}
	}
	fetch("acme")
	ids, err := st.JobIDs(ctx, model.JobFilter{}, 10)
	if err != nil || len(ids) != 1 {
		t.Fatalf("%v %v", ids, err)
	}
	if err := st.SetUserState(ctx, ids[0], model.StateApplied); err != nil {
		t.Fatal(err)
	}
	// What "Şirket ekle" stores for the name "Acme" and the board "acme-labs".
	if err := st.AddUserCompany(ctx, model.Company{Slug: "u-acme-labs", Name: "Acme", ATS: model.ATSAshby, Board: "acme-labs"}); err != nil {
		t.Fatal(err)
	}
	fetch("u-acme-labs")
	fetch("acme")
	second.jobs = second.jobs[1:] // the second board fills its opening; the first still lists a1
	fetch("u-acme-labs")
	fetch("acme")
	j, err := st.GetJob(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if j.Closed || j.CompanySlug != "acme" {
		t.Errorf("the job the user applied to: closed %v, board %q, address %s; its own board still lists it", j.Closed, j.CompanySlug, j.URL)
	}
}
