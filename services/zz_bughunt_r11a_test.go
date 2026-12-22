package services

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// Following an employer from a job added by link (pipeline.AddByURL) or from an
// alert e-mail (AddEmailJob); a posting of it then appears on Youthall.
func TestBughuntR11AFollowFromAddedJob(t *testing.T) {
	for _, co := range []model.Company{{Slug: "manual-acme", Name: "Acme", ATS: model.ATSManual}, {Slug: "email-acme", Name: "Acme", ATS: "email:linkedin"}} {
		t.Run(co.Slug, func(t *testing.T) {
			ctx := context.Background()
			st := openWatchStore(t)
			svc := NewSourceService(st, nil, nil)
			ids, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{collect.Normalize(co, sources.RawJob{SourceID: "u", Title: "Accountant", URL: "https://example.com/u"})})
			if err != nil {
				t.Fatal(err)
			}
			j, _ := st.GetJob(ctx, ids[0])
			if err := svc.WatchCompany(ctx, j.EmployerSlug, j.Company); err != nil {
				t.Fatal(err)
			}
			if _, _, err := st.UpsertJobs(ctx, "2026-12-12T00:00:00Z", []model.Job{collect.Normalize(model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSYouthall},
				sources.RawJob{SourceID: "2", Title: "Nurse", URL: "https://example.com/2"})}); err != nil {
				t.Fatal(err)
			}
			n := 0
			svc.Notify = func(_, _, _ string) error { n++; return nil }
			svc.notifyWatchedJobs(ctx, "2026-12-11T00:00:00Z")
			if n != 1 {
				t.Errorf("Acme is followed (slug %q), its new posting gave %d notifications, want 1", j.EmployerSlug, n)
			}
		})
	}
}
