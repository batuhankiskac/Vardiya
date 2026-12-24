package collect

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// A keyword filter set after applying called the job closed, although the
// board still listed it.
func TestBughuntR39DFilterKeepsTrackedJobOpen(t *testing.T) {
	ctx := context.Background()
	co := model.Company{Slug: "ornek", Name: "Ornek", ATS: model.ATSLever, Board: "ornek"}
	src := &bhSource{ats: model.ATSLever, jobs: []sources.RawJob{
		{SourceID: "1", Title: "Muhasebe Uzmanı", URL: "https://example.com/1"},
		{SourceID: "2", Title: "Depo Elemanı", URL: "https://example.com/2"},
		{SourceID: "3", Title: "Hemşire", URL: "https://example.com/3"},
	}}
	st, c := bhSetup(t, co, src)
	bhFetch(t, c, "ornek")
	l, err := st.ListJobs(ctx, model.JobFilter{Query: "Muhasebe"}, model.Page{Limit: 5})
	if err != nil || len(l.Items) != 1 {
		t.Fatalf("%+v %v", l, err)
	}
	id := l.Items[0].ID
	if err := st.SetUserState(ctx, id, model.StateApplied); err != nil {
		t.Fatal(err)
	}
	if err := st.SetCompanyConfig(ctx, "ornek", []string{"hemşire"}, nil); err != nil {
		t.Fatal(err)
	}
	bhFetch(t, c, "ornek")
	if j, err := st.GetJob(ctx, id); err != nil || j.Closed {
		t.Errorf("the job applied to is closed: %+v %v", j.Closed, err)
	}
	if n := bhOpen(t, st); n != 2 {
		t.Errorf("open jobs = %d, want 2", n)
	}
	src.jobs = src.jobs[1:] // gone from the board
	bhFetch(t, c, "ornek")
	if j, err := st.GetJob(ctx, id); err != nil || !j.Closed {
		t.Errorf("a job gone from the board must close: %v", err)
	}
}
