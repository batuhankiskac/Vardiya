package store

import (
	"fmt"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The pay of a feed is gone with the employer's new posting; what the AI then reads in the
// employer's own text must not be overwritten by that feed.
func TestR88AFeedMarkOutlivesItsPay(t *testing.T) {
	yes := 70000.0
	L, F := model.ATSLever, model.ATS("remotive")
	for _, c := range []struct {
		name  string
		first []model.Job
		want  string
	}{
		{"control: no feed named a pay before", []model.Job{r87pay(L, "k", "k", "", 0, nil)}, "70.000 TL =70000 llm"},
		{"control: another feed named it", []model.Job{r87pay(L, "k", "k", "", 0, nil), r87pay("remoteok", "g", "k", "80", 80, nil)}, "70.000 TL =70000 llm"},
		{"this feed named it for the old posting", []model.Job{r87pay(L, "k", "k", "", 0, nil), r87pay(F, "f", "k", "90", 90, nil)}, "70.000 TL =70000 llm"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			st, err := Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			day := 10
			put := func(j model.Job) (id int64) {
				ids, _, err := st.UpsertJobs(ctx, fmt.Sprintf("2026-12-%dT10:00:00Z", day), []model.Job{j})
				if err != nil {
					t.Fatal(err)
				}
				day++
				return ids[0]
			}
			for _, j := range c.first {
				put(j)
			}
			again := r87pay(L, "k2", "k", "", 0, nil) // the employer publishes the opening again
			again.SourceID, again.DescriptionText = "k2", "Net pay 70.000 TL"
			id := put(again)
			j, _ := st.GetJob(ctx, id)
			t.Logf("published again: %q %v", r87show(j), j.FieldSrc)
			if err := st.ApplyExtraction(ctx, id, Patch{SalaryText: "70.000 TL", SalaryMin: &yes, SalaryMax: &yes, SalaryCurrency: "TRY"}, "2026-12-14T11:00:00Z"); err != nil {
				t.Fatal(err)
			}
			j, _ = st.GetJob(ctx, id)
			t.Logf("read: %q %v", r87show(j), j.FieldSrc)
			put(r87pay(F, "f", "k", "90", 90, nil))
			j, _ = st.GetJob(ctx, id)
			if got := r87show(j); got != c.want {
				t.Errorf("%q, want %q (%v)", got, c.want, j.FieldSrc)
			}
		})
	}
}
