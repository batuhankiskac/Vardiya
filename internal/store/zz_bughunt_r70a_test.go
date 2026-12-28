package store

import (
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 70, reviewer A. "Hollandaca" is the everyday word for Dutch; the table of
// textnorm knows only "Felemenkçe", and no Croatian, Slovak or Slovenian.
func TestR70ALanguagesOutsideTheTable(t *testing.T) {
	const head = "We are looking for a nurse. "
	for _, c := range []struct {
		name, lang, en string
		stays, want    bool
	}{
		{"Hollandaca", "Hollandaca (C1)", "Dutch at C1 level is a must.", true, true},
		{"Hırvatça", "Hırvatça (C1)", "Croatian at C1 level is a must.", true, true},
		{"control: Felemenkçe", "Felemenkçe (C1)", "Dutch at C1 level is a must.", true, true},
		{"control: Almanca", "Almanca (C1)", "German at C1 level is a must.", true, true},
		{"control: Almanca taken out", "Almanca (C1)", "German at C1 level is a must.", false, false},
	} {
		s := openTest(t)
		j := job("acme", "Nurse", "Ankara", model.EmploymentUnknown, model.RemoteUnknown, "a1")
		j.DescriptionText = head + "Fluent English required. " + c.en
		_, err := s.ApplyFetch(ctx, "acme", r59bDay1, []model.Job{j})
		r59bMust(t, err)
		var id int64
		r59bMust(t, s.DB().QueryRow(`SELECT id FROM jobs`).Scan(&id))
		r59bMust(t, s.ApplyExtraction(ctx, id, Patch{Summary: "s", Requirements: model.Requirements{Languages: []string{"İngilizce (iyi)", c.lang}},
			Evidence: []model.Evidence{{Field: "languages", Quote: "Fluent English required."}}}, r59bDay1))
		j.DescriptionText = head + "Very good English."
		if c.stays {
			j.DescriptionText += " " + c.en
		}
		_, err = s.ApplyFetch(ctx, "acme", r59bDay2, []model.Job{j})
		r59bMust(t, err)
		g, err := s.GetJob(ctx, id)
		r59bMust(t, err)
		if got := slices.Contains(g.Requirements.Languages, c.lang); got != c.want {
			t.Errorf("%s: languages %q, kept = %v, want %v", c.name, g.Requirements.Languages, got, c.want)
		}
	}
}
