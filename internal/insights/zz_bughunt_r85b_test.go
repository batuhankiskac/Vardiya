package insights

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r85bPay(j model.Job, text string, lo, hi float64) model.Job {
	j.SalaryText, j.SalaryMin, j.SalaryMax, j.SalaryCurrency, j.SalaryPeriod = text, &lo, &hi, "TRY", "month"
	return j
}

// The employer's own board states no pay, the copy on a job site does. After "Merge" the
// kept job must know it: the copy is no longer shown or counted anywhere. The deadline of
// the copy does move, and a posting that two sources bring under one key keeps the pay.
func TestBughuntR85BMergeLosesPay(t *testing.T) {
	ctx := context.Background()
	base := func(src model.ATS, id string) model.Job {
		return model.Job{CanonicalKey: "ornek|" + id, Source: src, SourceID: id, URL: "https://x.example/" + id, Title: "Servis Hemşiresi", Company: "Örnek Hastane", City: "İzmir", Country: "TR", RoleCategory: "healthcare"}
	}
	run := func(t *testing.T, kept, dup model.Job) (*store.Store, int64, int64) {
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{kept, dup})
		if err != nil || ids[0] == ids[1] {
			t.Fatal(ids, err)
		}
		if err := st.MergeJobs(ctx, ids[1], ids[0], "2026-12-16T12:00:00Z"); err != nil {
			t.Fatal(err)
		}
		return st, ids[0], ids[1]
	}
	report := func(t *testing.T, st *store.Store) SalaryReport {
		e := &Engine{Store: st, Profile: func() (*profile.Profile, error) { return nil, nil }}
		r, err := e.Salary(ctx, ScopeAll, 0)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	t.Run("pay of the copy", func(t *testing.T) {
		dup := r85bPay(base(model.ATSYouthall, "b"), "55.000 - 65.000 TL", 55000, 65000)
		dup.DeadlineAt = "2027-01-20T20:59:59Z"
		st, kept, _ := run(t, base(model.ATSLever, "a"), dup)
		j, err := st.GetJob(ctx, kept)
		if err != nil {
			t.Fatal(err)
		}
		if j.DeadlineAt != dup.DeadlineAt {
			t.Errorf("control: deadline %q", j.DeadlineAt)
		}
		if j.SalaryText == "" || j.SalaryMin == nil {
			t.Errorf("the kept job states no pay (%q), the merged copy says 55.000 - 65.000 TL", j.SalaryText)
		}
		if r := report(t, st); r.Jobs != 1 || r.WithPay != 1 {
			t.Errorf("salary report: %d jobs, %d with pay; want 1 and 1", r.Jobs, r.WithPay)
		}
	})
	t.Run("control: the kept job's own pay wins, once", func(t *testing.T) {
		st, kept, dup := run(t, r85bPay(base(model.ATSLever, "a"), "60.000 TL", 60000, 60000), r85bPay(base(model.ATSYouthall, "b"), "55.000 - 65.000 TL", 55000, 65000))
		if j, _ := st.GetJob(ctx, kept); j.SalaryText != "60.000 TL" {
			t.Errorf("pay %q", j.SalaryText)
		}
		if r := report(t, st); r.Jobs != 1 || r.WithPay != 1 {
			t.Errorf("%d jobs, %d with pay", r.Jobs, r.WithPay)
		}
		if err := st.UnmergeJob(ctx, dup); err != nil {
			t.Fatal(err)
		}
		if r := report(t, st); r.Jobs != 2 || r.WithPay != 2 {
			t.Errorf("after the undo %d jobs, %d with pay", r.Jobs, r.WithPay)
		}
	})
	t.Run("control: undo leaves the kept job without pay", func(t *testing.T) {
		st, kept, dup := run(t, base(model.ATSLever, "a"), r85bPay(base(model.ATSYouthall, "b"), "55.000 - 65.000 TL", 55000, 65000))
		if err := st.UnmergeJob(ctx, dup); err != nil {
			t.Fatal(err)
		}
		a, _ := st.GetJob(ctx, kept)
		b, _ := st.GetJob(ctx, dup)
		if a.SalaryText != "" || a.SalaryMin != nil || b.SalaryText == "" {
			t.Errorf("kept %q, copy %q", a.SalaryText, b.SalaryText)
		}
	})
	t.Run("control: one key from two sources keeps the pay", func(t *testing.T) {
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		a, b := base(model.ATSLever, "a"), r85bPay(base(model.ATSYouthall, "b"), "55.000 - 65.000 TL", 55000, 65000)
		b.CanonicalKey = a.CanonicalKey
		ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{a, b})
		if err != nil || ids[0] != ids[1] {
			t.Fatal(ids, err)
		}
		if j, _ := st.GetJob(ctx, ids[0]); j.SalaryText == "" {
			t.Error("no pay")
		}
	})
}
