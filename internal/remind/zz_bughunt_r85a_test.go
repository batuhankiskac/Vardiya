package remind

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// One posting from two sources, both saved: both were reminded of, then the copy is merged and
// the merge undone. The user has seen the reminder of the kept job already.
func TestR85AUndoneMergeBothReminded(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		apart bool // the two were reminded of at different minutes
		merge bool
		want  int
	}{
		{"control: never merged", false, false, 2},
		{"control: reminded a minute apart", true, true, 2},
		{"reminded together, merged and undone", false, true, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			now := time.Now().UTC().Truncate(time.Second)
			end := now.Add(20 * time.Hour)
			job := func(src model.ATS, id string) model.Job {
				return model.Job{CanonicalKey: id, Source: src, SourceID: id, URL: "https://x/" + id, Title: "Nurse", Company: "Acme", CompanySlug: "acme", DeadlineAt: model.FormatTime(end),
					Postings: []model.Posting{{Source: src, SourceID: id, URL: "https://x/" + id}}}
			}
			if _, _, err := st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{job(model.ATSLever, "a"), job(model.ATSGreenhouse, "b")}); err != nil {
				t.Fatal(err)
			}
			var a, b int64
			st.DB().QueryRow(`SELECT id FROM jobs WHERE canonical_key = 'a'`).Scan(&a)
			st.DB().QueryRow(`SELECT id FROM jobs WHERE canonical_key = 'b'`).Scan(&b)
			var sent []int64
			s := &Scheduler{Store: st, Now: func() time.Time { return now }, Config: func(context.Context) Config { return Config{Deadline: true} },
				Send: func(c Candidate) error { sent = append(sent, c.JobID); return nil }}
			_ = st.SetUserState(ctx, a, model.StateSaved)
			if c.apart {
				_, _, _ = s.Tick(ctx)
				now = now.Add(time.Minute)
			}
			_ = st.SetUserState(ctx, b, model.StateSaved)
			_, _, _ = s.Tick(ctx)
			if len(sent) != 2 {
				t.Fatal(sent)
			}
			if c.merge {
				if err := st.MergeJobs(ctx, a, b, model.FormatTime(now)); err != nil {
					t.Fatal(err)
				}
				if err := st.UnmergeJob(ctx, a); err != nil {
					t.Fatal(err)
				}
			}
			now = now.Add(time.Minute)
			_, _, _ = s.Tick(ctx)
			if len(sent) != c.want {
				t.Errorf("reminded of %v (a=%d, b=%d), want %d notices", sent, a, b, c.want)
			}
		})
	}
}

// a was reminded of and merged into b, then b into c. The merge of b is undone, then that of a.
func TestR85AUndoneChain(t *testing.T) {
	ctx := context.Background()
	for _, chain := range []bool{false, true} {
		st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		now := time.Now().UTC().Truncate(time.Second)
		var jobs []model.Job
		for _, id := range []string{"a", "b", "c"} {
			jobs = append(jobs, model.Job{CanonicalKey: id, Source: model.ATSLever, SourceID: id, URL: "https://x/" + id, Title: "Nurse " + id, Company: "Acme", CompanySlug: "acme", DeadlineAt: model.FormatTime(now.Add(20 * time.Hour)),
				Postings: []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x/" + id}}})
		}
		if _, _, err := st.UpsertJobs(ctx, model.FormatTime(now), jobs); err != nil {
			t.Fatal(err)
		}
		id := func(k string) (n int64) {
			st.DB().QueryRow(`SELECT id FROM jobs WHERE canonical_key = ?`, k).Scan(&n)
			return
		}
		a, b, c := id("a"), id("b"), id("c")
		var sent []int64
		s := &Scheduler{Store: st, Now: func() time.Time { return now }, Config: func(context.Context) Config { return Config{Deadline: true} },
			Send: func(c Candidate) error { sent = append(sent, c.JobID); return nil }}
		_ = st.SetUserState(ctx, a, model.StateSaved)
		_, _, _ = s.Tick(ctx)
		must := func(err error) {
			if err != nil {
				t.Fatal(err)
			}
		}
		must(st.MergeJobs(ctx, a, b, model.FormatTime(now)))
		if chain {
			must(st.MergeJobs(ctx, b, c, model.FormatTime(now)))
			must(st.UnmergeJob(ctx, b))
		}
		must(st.UnmergeJob(ctx, a))
		_ = st.SetUserState(ctx, b, model.StateSaved)
		_, _, _ = s.Tick(ctx)
		if len(sent) < 2 || sent[len(sent)-1] != b {
			t.Errorf("chain %v: reminded of %v, b=%d was never reminded of", chain, sent, b)
		}
	}
}
