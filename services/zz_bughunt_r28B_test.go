package services

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestBughuntR28BUserCountryUK(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ids, _, err := st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{{Source: model.ATSManual, SourceID: "1", Title: "Nurse", Company: "X", CompanySlug: "x", CanonicalKey: "x|nurse|"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := NewJobService(st).SetUserField(ctx, ids[0], "country", "uk"); err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(ctx, ids[0]); j.Country != "GB" {
		t.Errorf("country %q, want GB like every board stores it", j.Country)
	}
}
