package interview

import (
	"context"
	"fmt"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r72aCopy(t *testing.T, e *Engine, kept int64, n int) int64 {
	t.Helper()
	ctx := context.Background()
	j, err := e.Store.GetJob(ctx, kept)
	if err != nil {
		t.Fatal(err)
	}
	s := fmt.Sprint(n)
	j.ID, j.CanonicalKey, j.SourceID, j.URL = 0, "acme|intern|copy"+s, s, "https://x/"+s
	j.Postings = []model.Posting{{Source: model.ATSLever, SourceID: s, URL: "https://x/" + s}}
	if _, err := e.Store.ApplyFetch(ctx, "acme", "2026-12-20T10:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := e.Store.DB().QueryRow(`SELECT MAX(id) FROM jobs`).Scan(&id); err != nil || id == kept {
		t.Fatal("setup: no copy", err)
	}
	return id
}

func TestR72APrepOfAChainComesBack(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name       string
		answerLast bool
		chain      bool
	}{{"chain, answered on both", true, true}, {"control: chain, answered on the middle one only", false, true}, {"control: one merge", true, false}} {
		t.Run(c.name, func(t *testing.T) {
			e, last, _ := newEngine(t, &fakeRunner{answers: map[string]string{"interview_questions": reply(goodQ)}})
			mid := r72aCopy(t, e, last, 2)
			first := r72aCopy(t, e, last, 3)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			p, err := e.Generate(ctx, first, false, "")
			must(err)
			if c.chain {
				must(e.Store.MergeJobs(ctx, first, mid, "2026-12-21T10:00:00Z"))
				_, err = e.SaveAnswer(ctx, mid, p.Questions[0].ID, "one")
				must(err)
				must(e.Store.MergeJobs(ctx, mid, last, "2026-12-22T10:00:00Z"))
			} else {
				must(e.Store.MergeJobs(ctx, first, last, "2026-12-21T10:00:00Z"))
			}
			if c.answerLast {
				_, err = e.SaveAnswer(ctx, last, p.Questions[0].ID, "two")
				must(err)
			}
			must(e.Delete(ctx, last))
			if p, err := e.Get(ctx, last); err != nil || p != nil {
				t.Errorf("back again: job %d answer %q %v", p.JobID, p.Questions[0].Answer, err)
			}
		})
	}
}

// Undo, work on the copy, merge again: deleting the kept job's one deletes work never shown there.
func TestR72ADeleteTakesWorkOfTheCopy(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name         string
		keptOwn, wrk bool // the kept job has a preparation made from the copy's; the copy's was worked on after the undo
	}{{"made from the copy's, then worked on apart", true, true}, {"control: made from the copy's, not touched since", true, false}} {
		t.Run(c.name, func(t *testing.T) {
			e, kept, _ := newEngine(t, &fakeRunner{answers: map[string]string{"interview_questions": reply(goodQ)}})
			cp := r72aCopy(t, e, kept, 2)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			p, err := e.Generate(ctx, cp, false, "")
			must(err)
			must(e.Store.MergeJobs(ctx, cp, kept, "2026-12-21T10:00:00Z"))
			_, err = e.SaveAnswer(ctx, kept, p.Questions[0].ID, "one")
			must(err)
			if c.wrk {
				must(e.Store.UnmergeJob(ctx, cp))
				_, err = e.SaveAnswer(ctx, cp, p.Questions[0].ID, "long answer written on the copy")
				must(err)
				must(e.Store.MergeJobs(ctx, cp, kept, "2026-12-22T10:00:00Z"))
			}
			if g, _ := e.Get(ctx, kept); g == nil || g.Questions[0].Answer != "one" {
				t.Fatalf("setup: %+v", g)
			}
			must(e.Delete(ctx, kept))
			g, err := e.Get(ctx, kept)
			must(err)
			if (g != nil) != c.wrk {
				t.Errorf("preparation of the copy still there: %v, want %v", g != nil, c.wrk)
			}
		})
	}
}
