package store

import (
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR89bMergeHidesAnApplication(t *testing.T) {
	for _, c := range []struct {
		name  string
		steps []model.UserState
	}{
		{"control: only hidden", []model.UserState{model.StateHidden}},
		{"control: saved and hidden", []model.UserState{model.StateSaved, model.StateHidden}},
		{"control: still at interview", []model.UserState{model.StateApplied, model.StateInterview}},
		{"refused, then saved to try again", []model.UserState{model.StateApplied, model.StateInterview, model.StateRejected, model.StateSaved}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			st, err := Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			a, b := r87pay("lever", "a", "a", "", 0, nil), r87pay("remotive", "b", "b", "", 0, nil)
			ids, _, err := st.UpsertJobs(ctx, "2026-12-10T10:00:00Z", []model.Job{a, b})
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range c.steps {
				if err := st.SetUserState(ctx, ids[0], s); err != nil {
					t.Fatal(err)
				}
			}
			count := func() (applied, interviews int) {
				js, err := st.FunnelJobs(ctx)
				if err != nil {
					t.Fatal(err)
				}
				for _, j := range js {
					if slices.Contains(j.HistoryStates, "applied") {
						applied++
					}
					if slices.Contains(j.HistoryStates, "interview") {
						interviews++
					}
				}
				return
			}
			a0, i0 := count()
			w0, _ := st.WeeklySummary(ctx, "2020-01-01T00:00:00Z")
			err = st.MergeJobs(ctx, ids[0], ids[1], "2026-12-11T10:00:00Z")
			a1, i1 := count()
			w1, _ := st.WeeklySummary(ctx, "2020-01-01T00:00:00Z")
			t.Logf("merge: %v; week %+v -> %+v", err, w0, w1)
			if a0 != a1 || i0 != i1 {
				t.Errorf("funnel: applied %d -> %d, interviews %d -> %d", a0, a1, i0, i1)
			}
		})
	}
}
