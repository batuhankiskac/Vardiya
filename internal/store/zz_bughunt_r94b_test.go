package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// "ß" is written "ss" in capitals, in Switzerland and on every keyboard without it. The
// search folds "ö", "ş" and "ı", but not "ß".
func TestBughuntR94BSearchSharpS(t *testing.T) {
	s := openTest(t)
	for i, title := range []string{"Koch Großküche", "Pfleger Strassenambulanz", "Hemşire Yoğun Bakım"} {
		if _, _, err := s.UpsertJobs(ctx, "2026-12-28T10:00:00Z", []model.Job{job("Acme", title, "Berlin", "", "", string(rune('a'+i)))}); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		q    string
		want int
	}{
		{"GROSSKÜCHE", 1},
		{"Grosskuche", 1},
		{"Straßenambulanz", 1},
		// Controls: right today.
		{"Großküche", 1},
		{"großkuche", 1},
		{"Strassenambulanz", 1},
		{"HEMSIRE YOGUN", 1},
		{"Groskuche", 0},
		{"Zahnarzt", 0},
	} {
		l, err := s.ListJobs(ctx, model.JobFilter{Query: c.q}, model.Page{Limit: 10})
		if err != nil || l.Total != c.want {
			t.Errorf("%q finds %d postings, want %d (%v)", c.q, l.Total, c.want, err)
		}
	}
}
