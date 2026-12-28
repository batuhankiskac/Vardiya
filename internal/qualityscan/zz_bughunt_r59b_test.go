// file: internal/qualityscan/zz_bughunt_r59b_test.go
package qualityscan

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

var r59bNow = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func r59bAgo(days int) string { return model.FormatTime(r59bNow.AddDate(0, 0, -days)) }

// r59bStore holds one opening on the employer's board and on a job site.
func r59bStore(t *testing.T, keptAge, copyAge int) (st *store.Store, kept, dup int64) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	a, b := job("acme", "Acme", "Hemşire", "greenhouse"), job("kariyer-acme", "Acme", "Hemşire", "kariyer")
	a.PostedAt, b.PostedAt = r59bAgo(keptAge), r59bAgo(copyAge)
	for _, j := range []model.Job{a, b} {
		if _, err := st.ApplyFetch(context.Background(), j.CompanySlug, model.FormatTime(r59bNow), []model.Job{j}); err != nil {
			t.Fatal(err)
		}
	}
	return st, 1, 2
}

func r59bInbox(t *testing.T, st *store.Store) map[int64][]string {
	t.Helper()
	if _, err := Run(context.Background(), st, r59bNow); err != nil {
		t.Fatal(err)
	}
	l, err := st.ListJobs(context.Background(), model.JobFilter{HideClosed: true, HideStale: true}, model.Page{})
	if err != nil {
		t.Fatal(err)
	}
	m := map[int64][]string{}
	for _, j := range l.Items {
		m[j.ID] = j.Flags
	}
	return m
}

// The kept job stands for its copies: an opening a job site has published ten days
// ago is not old because the first posting is.
func TestR59BFreshCopyKeepsTheMergedJobVisible(t *testing.T) {
	for _, c := range []struct {
		name          string
		keptAge, copy int
		merge         bool
		want          int
	}{
		{"control: not merged, the fresh posting is listed", 65, 10, false, 1},
		{"control: both fresh", 20, 10, true, 1},
		{"control: both old", 65, 70, true, 0},
		{"old posting kept, fresh copy", 65, 10, true, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, kept, dup := r59bStore(t, c.keptAge, c.copy)
			if c.merge {
				if err := st.MergeJobs(context.Background(), dup, kept, r59bAgo(8)); err != nil {
					t.Fatal(err)
				}
			}
			if got := r59bInbox(t, st); len(got) != c.want {
				j, _ := st.GetJob(context.Background(), kept)
				t.Errorf("inbox %v, want %d jobs; kept job closed=%v flags=%+v", got, c.want, j.Closed, j.Flags)
			}
		})
	}
}

// The user has hidden the copy, as the panel offers: nothing is left to decide.
func TestR59BHiddenCopyIsNoDuplicateAnyMore(t *testing.T) {
	st, kept, dup := r59bStore(t, 5, 5)
	if got := r59bInbox(t, st); len(got) != 2 || len(got[kept]) != 1 || got[kept][0] != "duplicate" { // control
		t.Fatalf("before: %v", got)
	}
	if err := st.SetUserState(context.Background(), dup, model.StateHidden); err != nil {
		t.Fatal(err)
	}
	got := r59bInbox(t, st)
	if len(got) != 1 { // control: one row is left
		t.Fatalf("after: %v", got)
	}
	if len(got[kept]) != 0 {
		t.Errorf("the only visible posting is still marked %v", got[kept])
	}
}
