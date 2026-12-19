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
		// General platforms serve every profession: no seeded tech filter.
		if len(c.Queries) != 0 || len(c.Keywords) != 0 || c.Pack != "" {
			t.Errorf("%s: want empty queries/keywords and no pack, got %+v", slug, c)
		}
	}
	if c := bySlug["kariyerkapisi"]; c.ATS != model.ATSKariyerKapisi || c.ATS.Kind() != model.KindPlatform || c.Pack != model.PackPublic || len(c.Keywords) != 0 || len(c.Queries) != 0 {
		t.Errorf("kariyerkapisi: want a general platform in the public pack, got %+v", c)
	}
	for _, slug := range []string{"vertigogames", "rapsodo", "oredata", "complead", "hyperlab"} {
		c, ok := bySlug[slug]
		if !ok || c.ATS != model.ATSWorkable || c.Board == "" || c.Note == "" {
			t.Errorf("workable board %s: %+v present=%v", slug, c, ok)
		}
	}
}

func TestEmbeddedPacksAndGeneralDefaults(t *testing.T) {
	list, err := Companies()
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]model.Company{}
	for _, c := range list {
		by[c.Slug] = c
	}
	if c := by["kariyer"]; len(c.Queries) != 0 || len(c.Keywords) != 0 || c.Pack != "" {
		t.Errorf("kariyer must be general: %+v", c)
	}
	for _, slug := range []string{"hackernews", "weworkremotely", "remotive", "remoteok", "himalayas", "arbeitnow"} {
		if by[slug].Pack != model.PackTech {
			t.Errorf("%s: pack = %q, want tech", slug, by[slug].Pack)
		}
		if len(by[slug].Keywords) != 0 {
			t.Errorf("%s: seeded keywords should be empty (keep everything)", slug)
		}
	}
	for _, c := range list {
		if c.Pack != "" && c.Pack != model.PackTech && c.Pack != model.PackPublic {
			t.Errorf("%s: unknown pack %q", c.Slug, c.Pack)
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
