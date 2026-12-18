package apply

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

type switchingRunner struct {
	*fakeRunner
	onCall func(string)
}

func (r *switchingRunner) Run(ctx context.Context, task llm.Task, req llm.Request) (llm.Response, error) {
	r.onCall(task.Name)
	return r.fakeRunner.Run(ctx, task, req)
}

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

func TestGenerateStampsVariantMatchedToLoadedProfile(t *testing.T) {
	ctx := context.Background()
	backend, err := profile.Parse(testProfile)
	if err != nil {
		t.Fatal(err)
	}
	ai, err := profile.Parse(testProfile)
	if err != nil {
		t.Fatal(err)
	}
	ai.Preferences.RemoteOK = true // different content => different MatchVersion
	if profile.MatchVersion(backend) == profile.MatchVersion(ai) {
		t.Fatal("test profiles must differ")
	}
	profiles := map[string]*profile.Profile{"backend": backend, "ai": ai}
	active := "backend"
	runner := &switchingRunner{fakeRunner: okRunner(), onCall: func(string) {}}
	e, jobID := newEngine(t, runner)
	e.Profile = func() (*profile.Profile, error) { return profiles[active], nil }
	e.Variant = func() string { return active }

	// The user switches variant while the first LLM call is in flight: the
	// package must stay stamped with the variant whose profile it actually used.
	runner.onCall = func(task string) {
		if task == "apply_select" {
			active = "ai"
		}
	}
	v, err := e.Generate(ctx, jobID, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v.ProfileVariant != "backend" || v.ProfileVersion != profile.MatchVersion(backend) {
		t.Fatalf("generate stamp = variant %q version %q (want backend/%q)", v.ProfileVariant, v.ProfileVersion, profile.MatchVersion(backend))
	}
	row, err := e.Store.GetApplication(ctx, jobID)
	if err != nil || row.ProfileVariant != "backend" || row.ProfileVersion != profile.MatchVersion(backend) {
		t.Fatalf("stored = variant %q version %q, %v", row.ProfileVariant, row.ProfileVersion, err)
	}

	// Regenerate captures the active variant alongside the loaded profile too.
	active = "ai"
	runner.onCall = func(task string) {
		if task == "apply_letter" {
			active = "backend"
		}
	}
	v, err = e.Regenerate(ctx, jobID, "letter", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v.ProfileVariant != "ai" {
		t.Fatalf("regenerate stamped %q, want ai (loaded profile)", v.ProfileVariant)
	}
	if row, _ = e.Store.GetApplication(ctx, jobID); row.ProfileVariant != "ai" {
		t.Fatalf("stored after regenerate = %q, want ai", row.ProfileVariant)
	}
}
