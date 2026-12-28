package interview

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 70, reviewer B. The kept job of a merge shows its own preparation, or else the
// one of the copy. Deleting the shown one also deletes that of the copy, which was not
// on the screen: after the undo the answers the user wrote there are gone.
func TestR70BDeletePrepAfterMerge(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name                         string
		keptPrep, dupPrep, del, want bool
	}{
		{"control: nothing deleted", true, true, false, true},
		{"control: the copy's own is the one shown and deleted", false, true, true, false},
		{"both had one, the kept job's is deleted", true, true, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, kept, _ := newEngine(t, &fakeRunner{answers: map[string]string{"interview_questions": reply(goodQ)}})
			j, err := e.Store.GetJob(ctx, kept)
			if err != nil {
				t.Fatal(err)
			}
			j.ID, j.CanonicalKey, j.SourceID, j.URL = 0, "acme|intern|copy", "2", "https://x/2"
			j.Postings = []model.Posting{{Source: model.ATSLever, SourceID: "2", URL: "https://x/2"}}
			if _, err := e.Store.ApplyFetch(ctx, "acme", "2026-12-20T10:00:00Z", []model.Job{j}); err != nil {
				t.Fatal(err)
			}
			var dup int64
			if err := e.Store.DB().QueryRow(`SELECT MAX(id) FROM jobs`).Scan(&dup); err != nil || dup == kept {
				t.Fatal("setup: no copy", err)
			}
			for id, has := range map[int64]bool{kept: c.keptPrep, dup: c.dupPrep} {
				if !has {
					continue
				}
				p, err := e.Generate(ctx, id, false, "")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := e.SaveAnswer(ctx, id, p.Questions[0].ID, "my answer"); err != nil {
					t.Fatal(err)
				}
			}
			if err := e.Store.MergeJobs(ctx, dup, kept, "2026-12-21T10:00:00Z"); err != nil {
				t.Fatal(err)
			}
			if c.del {
				if err := e.Delete(ctx, kept); err != nil {
					t.Fatal(err)
				}
			}
			if err := e.Store.UnmergeJob(ctx, dup); err != nil {
				t.Fatal(err)
			}
			p, err := e.Get(ctx, dup)
			if err != nil {
				t.Fatal(err)
			}
			if got := p != nil && p.Questions[0].Answer == "my answer"; got != c.want {
				t.Errorf("the copy has its answers after the undo: %v, want %v", got, c.want)
			}
		})
	}
}
