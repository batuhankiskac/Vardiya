package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The store writes the structured salary the calling layer parsed; it never
// parses itself (FAZ 6C). Parsing is covered by internal/salary tests, by
// collect.TestNormalizeParsesSalary (ingestion) and by
// startup.TestSalaryBackfill (the startup backfill).
func TestSalaryWrittenOnUpsert(t *testing.T) {
	s := openTest(t)
	a := job("acme", "Muhasebe Uzmanı", "Ankara", model.EmploymentFullTime, model.RemoteUnknown, "a")
	a.SalaryText = "35.000 - 45.000 TL net"
	min, max := 35000.0, 45000.0
	net := true
	a.SalaryMin, a.SalaryMax = &min, &max
	a.SalaryCurrency, a.SalaryPeriod, a.SalaryNet = "TRY", "month", &net
	b := job("acme", "Kasiyer", "Ankara", model.EmploymentFullTime, model.RemoteUnknown, "b")
	b.SalaryText = "Maaş + prim" // unreadable: the caller left the fields nil
	if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{a, b}); err != nil {
		t.Fatal(err)
	}
	ja, _ := s.GetJob(ctx, 1)
	if ja.SalaryMin == nil || *ja.SalaryMin != 35000 || *ja.SalaryMax != 45000 || ja.SalaryCurrency != "TRY" || ja.SalaryPeriod != "month" || ja.SalaryNet == nil || !*ja.SalaryNet {
		t.Errorf("written on upsert: %+v", ja)
	}
	if jb, _ := s.GetJob(ctx, 2); jb.SalaryMin != nil || jb.SalaryText != "Maaş + prim" {
		t.Errorf("unreadable text must stay text only: %+v", jb)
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
	// The parsed amounts travel with the text they were parsed from.
	min, max := 25.0, 25.0
	j, _ = MergeExtraction(model.Job{}, Patch{SalaryText: "$25/hr", SalaryMin: &min, SalaryMax: &max, SalaryCurrency: "USD", SalaryPeriod: "hour"})
	if j.SalaryMin == nil || *j.SalaryMin != 25 || j.SalaryCurrency != "USD" || j.SalaryPeriod != "hour" {
		t.Errorf("parsed amounts not merged with the text: %+v", j)
	}
	j, _ = MergeExtraction(model.Job{SalaryText: "40.000 TL"}, Patch{SalaryText: "$25/hr", SalaryMin: &min, SalaryMax: &max, SalaryCurrency: "USD", SalaryPeriod: "hour"})
	if j.SalaryMin != nil {
		t.Errorf("rejected text must not bring its amounts: %+v", j)
	}
}
