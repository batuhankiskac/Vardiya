package store

import (
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The model writes languages in Turkish ("İngilizce (iyi)", see the extraction prompt),
// also those of an English posting, whose text says "English".
func TestR69ALanguagesOfAnEnglishPosting(t *testing.T) {
	const head = "We are looking for a nurse. "
	for _, c := range []struct {
		name, en, de, text string
		langs              []string
		want               bool // German is still a condition
	}{
		{"English sentence reworded, German kept", "Fluent English required.", "German at C1 level is a must.",
			head + "Very good English. German at C1 level is a must.", []string{"İngilizce (iyi)", "Almanca (C1)"}, true},
		{"German taken out, English sentence kept", "Fluent English required.", "German at C1 level is a must.",
			head + "Fluent English required. A shuttle bus is provided for all of our nurses.", []string{"İngilizce (iyi)", "Almanca (C1)"}, false},
		{"control: Turkish, English sentence reworded", "İyi derecede İngilizce bilen.", "Almanca C1 zorunludur.",
			head + "İngilizce bilen. Almanca C1 zorunludur.", []string{"İngilizce (iyi)", "Almanca (C1)"}, true},
		{"control: Turkish, German taken out", "İyi derecede İngilizce bilen.", "Almanca C1 zorunludur.",
			head + "İyi derecede İngilizce bilen. Hemşirelerimiz için servis var.", []string{"İngilizce (iyi)", "Almanca (C1)"}, false},
		{"control: both gone", "Fluent English required.", "German at C1 level is a must.",
			head + "A shuttle bus is provided for all of our nurses.", []string{"İngilizce (iyi)", "Almanca (C1)"}, false},
		{"control: nothing about languages changed", "Fluent English required.", "German at C1 level is a must.",
			head + "Fluent English required. German at C1 level is a must. A shuttle bus is provided.", []string{"İngilizce (iyi)", "Almanca (C1)"}, true},
	} {
		s := openTest(t)
		j := job("acme", "Nurse", "Ankara", model.EmploymentUnknown, model.RemoteUnknown, "a1")
		j.DescriptionText = head + c.en + " " + c.de
		_, err := s.ApplyFetch(ctx, "acme", r59bDay1, []model.Job{j})
		r59bMust(t, err)
		var id int64
		r59bMust(t, s.DB().QueryRow(`SELECT id FROM jobs`).Scan(&id))
		r59bMust(t, s.ApplyExtraction(ctx, id, Patch{Summary: "s", Requirements: model.Requirements{Languages: c.langs},
			Evidence: []model.Evidence{{Field: "languages", Quote: c.en}}}, r59bDay1))
		j.DescriptionText = c.text
		_, err = s.ApplyFetch(ctx, "acme", r59bDay2, []model.Job{j})
		r59bMust(t, err)
		g, err := s.GetJob(ctx, id)
		r59bMust(t, err)
		if got := slices.Contains(g.Requirements.Languages, "Almanca (C1)"); got != c.want {
			t.Errorf("%s: languages %q, German kept = %v, want %v", c.name, g.Requirements.Languages, got, c.want)
		}
	}
}
