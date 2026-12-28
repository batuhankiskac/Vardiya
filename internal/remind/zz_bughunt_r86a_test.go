package remind

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// a and b were both reminded of and merged into c. Undoing one of the merges must not bring
// the reminder the user has seen for the copy that stays merged.
func TestR86AUndoOneOfTwoCopies(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name string
		undo string
	}{{"control: no undo", ""}, {"control: the second undone", "b"}, {"the first undone", "a"}} {
		st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		now := time.Now().UTC().Truncate(time.Second)
		var jobs []model.Job
		for _, id := range []string{"a", "b", "c"} {
			jobs = append(jobs, model.Job{CanonicalKey: id, Source: model.ATSLever, SourceID: id, URL: "https://x/" + id, Title: "Nurse", Company: "Acme", CompanySlug: "acme", DeadlineAt: model.FormatTime(now.Add(20 * time.Hour)),
				Postings: []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x/" + id}}})
		}
		if _, _, err := st.UpsertJobs(ctx, model.FormatTime(now), jobs); err != nil {
			t.Fatal(err)
		}
		ids := map[string]int64{}
		for _, k := range []string{"a", "b", "c"} {
			var n int64
			st.DB().QueryRow(`SELECT id FROM jobs WHERE canonical_key = ?`, k).Scan(&n)
			ids[k] = n
		}
		var sent []int64
		s := &Scheduler{Store: st, Now: func() time.Time { return now }, Config: func(context.Context) Config { return Config{Deadline: true} },
			Send: func(c Candidate) error { sent = append(sent, c.JobID); return nil }}
		_ = st.SetUserState(ctx, ids["a"], model.StateSaved)
		_ = st.SetUserState(ctx, ids["b"], model.StateSaved)
		_, _, _ = s.Tick(ctx)
		for _, k := range []string{"a", "b"} {
			if err := st.MergeJobs(ctx, ids[k], ids["c"], model.FormatTime(now)); err != nil {
				t.Fatal(err)
			}
		}
		_, _, _ = s.Tick(ctx)
		if len(sent) != 2 {
			t.Fatal(sent)
		}
		if c.undo != "" {
			if err := st.UnmergeJob(ctx, ids[c.undo]); err != nil {
				t.Fatal(err)
			}
		}
		_, _, _ = s.Tick(ctx)
		if len(sent) != 2 {
			t.Errorf("%s: %v, reminded of c=%d again", c.name, sent, ids["c"])
		}
	}
}
