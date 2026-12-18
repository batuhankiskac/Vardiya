package data

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

func TestEmbeddedCompanies(t *testing.T) {
	list, err := Companies()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) < 20 {
		t.Errorf("only %d companies", len(list))
	}
	reg := sources.DefaultRegistry()
	for _, c := range list {
		if _, ok := reg[c.ATS]; !ok {
			t.Errorf("%s: no adapter for %q", c.Slug, c.ATS)
		}
		for _, cc := range c.Countries {
			if len(cc) != 2 || cc != strings.ToUpper(cc) {
				t.Errorf("%s: bad country %q", c.Slug, cc)
			}
		}
	}
}

func TestEmbeddedTurkishPlatformsAndWorkable(t *testing.T) {
	list, err := Companies()
	if err != nil {
		t.Fatal(err)
	}
	bySlug := map[string]model.Company{}
	for _, c := range list {
		bySlug[c.Slug] = c
	}
	for slug, ats := range map[string]model.ATS{"secretcv": model.ATSSecretCV, "iskur": model.ATSISKUR} {
		c, ok := bySlug[slug]
		if !ok || c.ATS != ats || !ats.IsFeed() || ats.Kind() != model.KindPlatform {
			t.Errorf("%s: %+v present=%v", slug, c, ok)
		}
		if len(c.Queries) == 0 || len(c.Keywords) == 0 {
			t.Errorf("%s: missing default queries/keywords", slug)
		}
	}
	for _, slug := range []string{"vertigogames", "rapsodo", "oredata", "complead", "hyperlab"} {
		c, ok := bySlug[slug]
		if !ok || c.ATS != model.ATSWorkable || c.Board == "" || c.Note == "" {
			t.Errorf("workable board %s: %+v present=%v", slug, c, ok)
		}
	}
}

func TestParseCompaniesValidation(t *testing.T) {
	if _, err := ParseCompanies([]byte("companies:\n  - {slug: a, name: A, ats: lever, board: a}\n  - {slug: a, name: B, ats: lever, board: b}\n")); err == nil {
		t.Error("duplicate slug accepted")
	}
	if _, err := ParseCompanies([]byte("companies:\n  - {slug: a, name: A, ats: lever}\n")); err == nil {
		t.Error("missing board accepted")
	}
	list, err := ParseCompanies([]byte("companies:\n  - {slug: a, name: A, ats: lever, board: a, countries: [TR]}\n"))
	if err != nil || list[0].ATS != model.ATSLever || list[0].Countries[0] != "TR" {
		t.Errorf("%+v %v", list, err)
	}
}
