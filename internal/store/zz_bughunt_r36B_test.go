package store

import (
	"fmt"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Property: the employer's own posting decides the work mode and the employment
// type, in whatever order its board and a feed are read, and however often.
func TestBughuntR36BFeedKeepsOwnWorkMode(t *testing.T) {
	job := func(src model.ATS, id string, rem model.Remote, et model.EmploymentType) model.Job {
		return model.Job{CanonicalKey: "k", Source: src, SourceID: id, URL: "https://x/" + id, Title: "Muhasebe Uzmanı", Company: "Acme", CompanySlug: "acme",
			Remote: rem, EmploymentType: et, Postings: []model.Posting{{Source: src, SourceID: id, URL: "https://x/" + id}}}
	}
	own := job(model.ATSLever, "1", model.RemoteHybrid, model.EmploymentFullTime)
	silent := job(model.ATSLever, "1", model.RemoteUnknown, model.EmploymentUnknown)
	feed := job(model.ATSRemotive, "9", model.RemoteRemote, model.EmploymentPartTime)
	for i, c := range []struct {
		order []model.Job
		rem   model.Remote
		et    model.EmploymentType
	}{
		{[]model.Job{own, feed}, model.RemoteHybrid, model.EmploymentFullTime},
		{[]model.Job{feed, own}, model.RemoteHybrid, model.EmploymentFullTime},
		{[]model.Job{own, feed, own, feed, feed}, model.RemoteHybrid, model.EmploymentFullTime},
		{[]model.Job{silent, feed}, model.RemoteRemote, model.EmploymentPartTime}, // the board says nothing
	} {
		s := openTest(t)
		var id int64
		for n, j := range c.order {
			ids, _, err := s.UpsertJobs(ctx, fmt.Sprintf("2026-12-20T00:00:%02dZ", n), []model.Job{j})
			if err != nil {
				t.Fatal(err)
			}
			id = ids[0]
		}
		j, err := s.GetJob(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if j.Remote != c.rem || j.EmploymentType != c.et {
			t.Errorf("case %d: %s, %s; want %s, %s", i, j.Remote, j.EmploymentType, c.rem, c.et)
		}
	}
}
