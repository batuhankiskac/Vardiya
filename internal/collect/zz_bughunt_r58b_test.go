package collect

import (
	"slices"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Words of an occupation, a drip or a trial phase that look like a level.
func TestR58BOccupationIsNoLevel(t *testing.T) {
	beginner := &profile.Profile{Preferences: profile.Preferences{CareerStage: profile.StageNewGrad}}
	for _, c := range []struct {
		title string
		out   bool // excluded for a beginner
	}{
		{"Sistem Yöneticisi", false},
		{"Veritabanı Yöneticisi", false},
		{"Ağ ve Sistem Yöneticisi", false},
		{"IV Therapy Nurse", false},
		{"Registered Nurse - Level II Trauma Center", false},
		{"Phase II Clinical Research Nurse", false},
		{"Senior Living Caregiver", false},
		{"Teaching Fellow", false},
		{"System Administrator", false}, // controls
		{"Database Administrator", false},
		{"Satış Yöneticisi", true},
		{"Bilgi Sistemleri Müdürü", true},
		{"Mağaza Yöneticisi", true},
		{"Software Engineer II", true},
		{"Software Engineer IV", true},
		{"Senior Nurse", true},
		{"Senior Sistem Yöneticisi", true},
	} {
		j := model.Job{Title: c.title, Seniority: ClassifySeniority(c.title, model.EmploymentUnknown)}
		r := match.HardFilters(beginner, j, time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC))
		out := slices.ContainsFunc(r.Failed, func(f model.FilterOutcome) bool { return f.Filter == match.FilterSeniority })
		if out != c.out {
			t.Errorf("%q is %q: excluded for a new graduate %v, want %v", c.title, j.Seniority, out, c.out)
		}
	}
}
