package services

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// FAZ 6C behaviour proof: the legacy "business" role category still works
// end to end now that the store no longer expands it. The frontend filter
// panel can still send "business"; the service boundary expands it to the
// v0.8 office categories before the filter reaches the store, exactly like
// the store's buildWhere did before.
func TestListJobsExpandsLegacyBusinessRole(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mk := func(id, cat string) model.Job {
		return model.Job{
			CanonicalKey: "acme|job " + id + "|istanbul", Source: model.ATSLever, SourceID: id,
			URL: "https://x/" + id, Title: "Job " + id, Company: "Acme", CompanySlug: "acme",
			City: "İstanbul", RoleCategory: cat,
			Postings: []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x/" + id}},
		}
	}
	jobs := []model.Job{
		mk("1", "software"),           // not part of the legacy expansion
		mk("2", "finance-accounting"), // in roles.LegacyBusinessExpansion
		mk("3", "sales-marketing"),    // in roles.LegacyBusinessExpansion
		mk("4", "healthcare"),         // not part of the legacy expansion
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", jobs); err != nil {
		t.Fatal(err)
	}
	svc := NewJobService(st)
	leg, err := svc.ListJobs(ctx, model.JobFilter{RoleCategories: []string{"business"}}, model.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if leg.Total != 2 {
		t.Fatalf("legacy business filter = %d jobs, want 2 (the office categories)", leg.Total)
	}
	for _, it := range leg.Items {
		if it.RoleCategory == "software" || it.RoleCategory == "healthcare" {
			t.Errorf("legacy filter returned %q", it.RoleCategory)
		}
	}
	// The expanded form gives the same result (expansion is idempotent).
	exp, err := svc.ListJobs(ctx, model.JobFilter{RoleCategories: []string{"finance-accounting", "sales-marketing", "hr-admin", "operations-logistics", "customer-service", "legal"}}, model.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if exp.Total != leg.Total {
		t.Errorf("expanded filter = %d, legacy = %d", exp.Total, leg.Total)
	}
}
