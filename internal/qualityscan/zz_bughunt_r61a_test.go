// file: internal/qualityscan/zz_bughunt_r61a_test.go
package qualityscan

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// "2099-12-31" of the kept job says that there is no deadline. It hides the real one
// of the copy that is online, and the open job is closed as an old one.
func TestR61AFarDeadlineOfTheKeptJobHidesThatOfTheCopy(t *testing.T) {
	ctx, now := context.Background(), time.Now().UTC()
	at := func(days int) string { return model.FormatTime(now.AddDate(0, 0, days)) }
	for _, c := range []struct {
		name, kept, copy string
		closed           bool
	}{
		{"control: neither has one", "", "", true},
		{"control: only the copy has one", "", at(20), false},
		{"control: 2099 on the copy says nothing", "", "2099-12-31T00:00:00Z", true},
		{"2099 on the kept job", "2099-12-31T00:00:00Z", at(20), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			a, b := job("acme", "Acme", "Hemşire", "greenhouse"), job("kariyer-acme", "Acme", "Hemşire", "kariyer")
			a.PostedAt, b.PostedAt, a.DeadlineAt, b.DeadlineAt = at(-90), at(-90), c.kept, c.copy
			for _, j := range []model.Job{a, b} {
				if _, err := st.ApplyFetch(ctx, j.CompanySlug, model.FormatTime(now), []model.Job{j}); err != nil {
					t.Fatal(err)
				}
			}
			if err := st.MergeJobs(ctx, 2, 1, at(0)); err != nil {
				t.Fatal(err)
			}
			if _, err := Run(ctx, st, now); err != nil {
				t.Fatal(err)
			}
			if j, _ := st.GetJob(ctx, 1); j.Closed != c.closed {
				t.Errorf("closed %v, want %v (%+v)", j.Closed, c.closed, j.Flags)
			}
		})
	}
}
