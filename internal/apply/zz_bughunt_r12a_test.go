package apply

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// A bullet added from the profile, edited while the active variant lacks its
// fact: the next autosave must not forget that the user edited it.
func TestBughuntR12AEditedMarkLost(t *testing.T) {
	ctx := context.Background()
	r := okRunner()
	r.answers["apply_select"] = `{"fact_ids":["exp.atolye.b1"],"skills":["skill.go"],"rationale_tr":"Go."}`
	r.answers["apply_rephrase"] = `{"bullets":[{"fact_id":"exp.atolye.b1","text":"Added pagination endpoints to a Go REST service."}]}`
	e, jobID := newEngine(t, r)
	if _, err := e.Generate(ctx, jobID, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	// The user adds a second bullet from the profile.
	if _, err := e.SaveCV(ctx, jobID, []BulletEdit{{"exp.atolye.b1", ""}, {"proj.webserv.b1", ""}}); err != nil {
		t.Fatal(err)
	}
	p2, _ := profile.Parse(testProfile)
	p2.Projects = nil
	e.Profile = func() (*profile.Profile, error) { return p2, nil }
	edits := []BulletEdit{{"exp.atolye.b1", "Added pagination endpoints to a Go REST service."}, {"proj.webserv.b1", "My own words."}}
	for i := 1; i <= 2; i++ {
		v, err := e.SaveCV(ctx, jobID, edits)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range v.BulletViews {
			t.Logf("save %d: %s %q generated=%q edited=%v", i, b.FactID, b.Text, b.Generated, b.Edited)
			if b.FactID == "proj.webserv.b1" && !b.Edited {
				t.Errorf("save %d: the user's text %q is no longer marked as edited", i, b.Text)
			}
		}
	}
}
