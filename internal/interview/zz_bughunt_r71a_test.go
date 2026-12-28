package interview

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 71, reviewer A. The kept job of a merge shows the preparation of its copy. An answer
// saved there makes an own row of the kept job. Deleting it then removes only that row, and
// the preparation the user has just deleted is back at the next opening.
func TestR71ADeletedPrepComesBack(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name          string
		merged, write bool
	}{
		{"copy's preparation, answered on the kept job, deleted", true, true},
		{"control: copy's preparation, only read, deleted", true, false},
		{"control: no merge", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, kept, _ := newEngine(t, &fakeRunner{answers: map[string]string{"interview_questions": reply(goodQ)}})
			j, err := e.Store.GetJob(ctx, kept)
			if err != nil {
				t.Fatal(err)
			}
			from := kept
			if c.merged {
				j.ID, j.CanonicalKey, j.SourceID, j.URL = 0, "acme|intern|copy", "2", "https://x/2"
				j.Postings = []model.Posting{{Source: model.ATSLever, SourceID: "2", URL: "https://x/2"}}
				if _, err := e.Store.ApplyFetch(ctx, "acme", "2026-12-20T10:00:00Z", []model.Job{j}); err != nil {
					t.Fatal(err)
				}
				if err := e.Store.DB().QueryRow(`SELECT MAX(id) FROM jobs`).Scan(&from); err != nil || from == kept {
					t.Fatal("setup: no copy", err)
				}
			}
			p, err := e.Generate(ctx, from, false, "")
			if err != nil {
				t.Fatal(err)
			}
			if c.merged {
				if err := e.Store.MergeJobs(ctx, from, kept, "2026-12-21T10:00:00Z"); err != nil {
					t.Fatal(err)
				}
			}
			if c.write {
				if _, err := e.SaveAnswer(ctx, kept, p.Questions[0].ID, "my answer"); err != nil {
					t.Fatal(err)
				}
			}
			if err := e.Delete(ctx, kept); err != nil {
				t.Fatal(err)
			}
			if p, err := e.Get(ctx, kept); err != nil || p != nil {
				t.Errorf("after the deletion the job still shows %d questions (%v)", len(p.Questions), err)
			}
		})
	}
}
