package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestSalaryParsedOnUpsertAndBackfill(t *testing.T) {
	s := openTest(t)
	a := job("acme", "Muhasebe Uzmanı", "Ankara", model.EmploymentFullTime, model.RemoteUnknown, "a")
	a.SalaryText = "35.000 - 45.000 TL net"
	b := job("acme", "Kasiyer", "Ankara", model.EmploymentFullTime, model.RemoteUnknown, "b")
	b.SalaryText = "Maaş + prim"
	if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{a, b}); err != nil {
		t.Fatal(err)
	}
	ja, _ := s.GetJob(ctx, 1)
	if ja.SalaryMin == nil || *ja.SalaryMin != 35000 || *ja.SalaryMax != 45000 || ja.SalaryCurrency != "TRY" || ja.SalaryPeriod != "month" || ja.SalaryNet == nil || !*ja.SalaryNet {
		t.Errorf("parsed on upsert: %+v", ja)
	}
	if jb, _ := s.GetJob(ctx, 2); jb.SalaryMin != nil || jb.SalaryText != "Maaş + prim" {
		t.Errorf("unreadable text must stay text only: %+v", jb)
	}

	// Simulate rows from before the migration: text but no numbers.
	if _, err := s.db.ExecContext(ctx, `UPDATE jobs SET salary_min = NULL, salary_max = NULL, salary_currency = '', salary_period = '', salary_net = NULL`); err != nil {
		t.Fatal(err)
	}
	n, err := s.BackfillSalary(ctx)
	if err != nil || n != 1 {
		t.Fatalf("backfill = %d %v", n, err)
	}
	if n, _ := s.BackfillSalary(ctx); n != 0 {
		t.Errorf("backfill repeats work: %d", n)
	}
	rows, err := s.SalaryRows(ctx)
	if err != nil || len(rows) != 1 || rows[1].Max != 45000 || rows[1].Net == nil || !*rows[1].Net {
		t.Errorf("salary rows = %+v %v", rows, err)
	}

	// A refresh whose board dropped the pay text keeps what was known.
	a.SalaryText = ""
	if _, _, err := s.UpsertJobs(ctx, "2026-12-17T10:00:00Z", []model.Job{a}); err != nil {
		t.Fatal(err)
	}
	if ja, _ := s.GetJob(ctx, 1); ja.SalaryText == "" || ja.SalaryMin == nil {
		t.Errorf("pay text lost on refresh: %+v", ja)
	}
}

func TestMergeExtractionSalaryOnlyWhenEmpty(t *testing.T) {
	j, src := MergeExtraction(model.Job{}, Patch{SalaryText: "$25/hr"})
	if j.SalaryText != "$25/hr" || src["salary_text"] != SrcLLM {
		t.Errorf("fill empty: %q %v", j.SalaryText, src)
	}
	j, _ = MergeExtraction(model.Job{SalaryText: "40.000 TL"}, Patch{SalaryText: "$25/hr"})
	if j.SalaryText != "40.000 TL" {
		t.Errorf("board text replaced: %q", j.SalaryText)
	}
}
