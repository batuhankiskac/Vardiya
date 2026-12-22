package pipeline

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// PL-1: a quote made of punctuation folds to the empty string, which occurs in
// every posting; it must not verify an unproven value.
func TestBughuntPL1(t *testing.T) {
	var e Extraction
	d := "2026-12-31"
	e.Remote, e.Deadline = "remote", &d
	for _, f := range []string{"remote", "deadline"} {
		e.Evidence = append(e.Evidence, struct {
			Field string `json:"field"`
			Quote string `json:"quote"`
		}{f, "..."})
	}
	p, _ := BuildPatch(e, "Depoda çalışacak personel aranıyor.", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if p.Remote != "" || p.DeadlineAt != "" {
		t.Errorf("unproven values accepted: remote=%q deadline=%q", p.Remote, p.DeadlineAt)
	}
}

// PL-2: a pay quote must match whole words of the posting; "5.000 TL" does not
// occur in a posting that offers 35.000 TL.
func TestBughuntPL2(t *testing.T) {
	var e Extraction
	q := "5.000 TL net"
	e.SalaryText = &q
	if p, _ := BuildPatch(e, "Maaş: 35.000 TL net + yemek", time.Now()); p.SalaryText != "" {
		t.Errorf("salary %q accepted from a posting that says 35.000 TL", p.SalaryText)
	}
}

// PL-3: "unknown" means "the posting does not say" (store.Patch contract) and
// must not be stored as a city name.
func TestBughuntPL3(t *testing.T) {
	var e Extraction
	c := "unknown"
	e.City = &c
	p, _ := BuildPatch(e, "Personel aranıyor", time.Now())
	j, _ := store.MergeExtraction(model.Job{}, p)
	if j.City != "" {
		t.Errorf("city = %q, want empty", j.City)
	}
}
