package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The pay of merged copies through a chain, an undo and a fetch of the kept posting.
func TestR85PayOfMergedCopies(t *testing.T) {
	ctx := t.Context()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	job := func(id, pay string) model.Job {
		j := model.Job{CanonicalKey: id, Source: model.ATSLever, SourceID: id, URL: "https://x/" + id, Title: "Nurse", Company: "Acme", CompanySlug: "acme", SalaryText: pay,
			Postings: []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x/" + id}}}
		if pay != "" {
			n := 50000.0
			j.SalaryMin, j.SalaryMax, j.SalaryCurrency, j.SalaryPeriod = &n, &n, "TRY", "month"
		}
		return j
	}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{job("a", "pay a"), job("b", ""), job("c", ""), job("d", "pay d")})
	if err != nil {
		t.Fatal(err)
	}
	a, b, c, d := ids[0], ids[1], ids[2], ids[3]
	want := func(step string, id int64, pay string) {
		t.Helper()
		j, err := st.GetJob(ctx, id)
		if err != nil || j.SalaryText != pay || (j.SalaryMin != nil) != (pay != "") {
			t.Errorf("%s: %q (%v), want %q", step, j.SalaryText, err, pay)
		}
	}
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	do(st.MergeJobs(ctx, a, b, "2026-12-16T11:00:00Z"))
	want("a into b", b, "pay a")
	do(st.MergeJobs(ctx, b, c, "2026-12-16T12:00:00Z"))
	want("b into c", c, "pay a")
	want("b has none of its own", b, "")
	do(st.MergeJobs(ctx, d, c, "2026-12-16T13:00:00Z"))
	want("the first stays", c, "pay a")
	do(st.UnmergeJob(ctx, a))
	want("a gone", c, "pay d")
	want("a keeps its own", a, "pay a")
	fetch := func(pay string) {
		_, _, err := st.UpsertJobs(ctx, "2026-12-17T10:00:00Z", []model.Job{job("c", pay)})
		do(err)
	}
	fetch("")
	want("fetched without pay", c, "pay d")
	fetch("pay c")
	want("its own now", c, "pay c")
	do(st.UnmergeJob(ctx, d))
	want("undo keeps its own", c, "pay c")
}
