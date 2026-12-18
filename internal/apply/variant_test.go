package apply

import (
	"context"
	"testing"
)

func TestEngineStampsProfileVariant(t *testing.T) {
	ctx := context.Background()
	e, jobID := newEngine(t, okRunner())
	active := "backend"
	e.Variant = func() string { return active }

	v, err := e.Generate(ctx, jobID, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v.ProfileVariant != "backend" {
		t.Fatalf("view variant = %q", v.ProfileVariant)
	}
	row, err := e.Store.GetApplication(ctx, jobID)
	if err != nil || row.ProfileVariant != "backend" {
		t.Fatalf("row = %q, %v", row.ProfileVariant, err)
	}
	list, err := e.Store.ListApplications(ctx)
	if err != nil || len(list) != 1 || list[0].ProfileVariant != "backend" {
		t.Fatalf("list = %+v, %v", list, err)
	}

	// Regenerating a section records the variant active at that moment.
	active = "ai"
	v, err = e.Regenerate(ctx, jobID, "letter", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v.ProfileVariant != "ai" {
		t.Fatalf("regenerated variant = %q", v.ProfileVariant)
	}
	if row, _ = e.Store.GetApplication(ctx, jobID); row.ProfileVariant != "ai" {
		t.Fatalf("stored variant after regenerate = %q", row.ProfileVariant)
	}

	// A nil Variant (other callers, tests) stamps empty rather than failing.
	e.Variant = nil
	v, err = e.Regenerate(ctx, jobID, "letter", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v.ProfileVariant != "" {
		t.Fatalf("nil variant stamped %q", v.ProfileVariant)
	}
	if row, _ = e.Store.GetApplication(ctx, jobID); row.ProfileVariant != "" {
		t.Fatalf("stored variant with nil func = %q", row.ProfileVariant)
	}
}
