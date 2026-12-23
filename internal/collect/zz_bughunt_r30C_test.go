package collect

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// A country filter keeps an opening that is also in the wanted country, not
// only one whose first place is.
func TestBughuntR30CCountryFilterSeesEveryPlace(t *testing.T) {
	for _, tc := range []struct {
		loc, hint string
		want      bool
	}{
		{"Singapore / Ankara, Türkiye", "Singapore", true},
		{"Australia, Sydney / Turkey, Istanbul", "", true},
		{"Berlin, Germany; Istanbul, Turkey", "Germany", true},
		{"Ankara, Türkiye", "Turkey", true},
		{"Singapore", "Singapore", false},
		{"Berlin, Germany / Remote", "Germany", false},
		{"Istanbul Street, Berlin, Germany", "Germany", false},
		{"London / Paris", "", false},
	} {
		r := raw("1", "Engineer", tc.loc)
		r.CountryHint = tc.hint
		co := model.Company{Slug: "rapsodo", Name: "Rapsodo", ATS: model.ATSLever, Board: "b", Countries: []string{"TR"}}
		c, st := setup(t, &fakeSource{boards: map[string][]sources.RawJob{"b": {r}}}, []model.Company{co}, nil)
		if _, err := c.FetchCompanies(context.Background(), "rapsodo"); err != nil {
			t.Fatal(err)
		}
		if s, err := st.Stats(context.Background()); err != nil || (s.Open == 1) != tc.want {
			t.Errorf("%q (hint %q): open jobs = %d, kept should be %v (%v)", tc.loc, tc.hint, s.Open, tc.want, err)
		}
	}
}

// WordPress and RemoteOK send titles with HTML entities.
func TestBughuntR30CEntitiesInTitle(t *testing.T) {
	co := model.Company{Slug: "x-feed", Name: "Feed", ATS: "x-feed"}
	j := Normalize(co, sources.RawJob{SourceID: "1", URL: "https://x/1", Title: "R&#038;D Nurse &#8211; Children&#8217;s Ward", Company: "Johnson &amp; Johnson",
		Department: "Sales &amp; Care", LocationText: "K&#246;ln"})
	if j.Title != "R&D Nurse – Children’s Ward" || j.Company != "Johnson & Johnson" || j.Department != "Sales & Care" || j.LocationText != "Köln" {
		t.Errorf("job = %q at %q, %q, %q", j.Title, j.Company, j.Department, j.LocationText)
	}
	plain := Normalize(co, sources.RawJob{SourceID: "2", URL: "https://x/2", Title: "R&D Nurse – Children’s Ward", Company: "Johnson & Johnson"})
	if plain.CanonicalKey != Normalize(co, sources.RawJob{Title: "R&amp;D Nurse – Children’s Ward", Company: "Johnson &amp; Johnson"}).CanonicalKey {
		t.Error("the same job of two feeds has two keys")
	}
	for _, s := range []string{"R&D", "P&LT Manager", "Q&A; Support", "AT&T", "C++ & C#", "Sales&copy"} { // not entities
		if got := Normalize(co, sources.RawJob{Title: s}).Title; got != s {
			t.Errorf("%q became %q", s, got)
		}
	}
}

// A job stored with the entity in its title keeps its state when the clean
// title gives it a new key.
func TestBughuntR30CEntityTitleKeepsState(t *testing.T) {
	ctx := context.Background()
	co := model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSLever, Board: "b"}
	c, st := setup(t, &fakeSource{boards: map[string][]sources.RawJob{"b": {raw("1", "R&amp;D Nurse", "Ankara")}}}, []model.Company{co}, nil)
	old := Normalize(co, raw("1", "R&D Nurse", "Ankara"))
	old.Title, old.CanonicalKey = "R&amp;D Nurse", CanonicalKey("acme", "R&amp;D Nurse", "Ankara")
	ids, _, err := st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{old})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, ids[0], model.StateSaved); err != nil {
		t.Fatal(err)
	}
	if _, err := c.FetchCompanies(ctx, "acme"); err != nil {
		t.Fatal(err)
	}
	j, err := st.GetJob(ctx, ids[0])
	if s, _ := st.Stats(ctx); err != nil || s.Jobs != 1 || j.Title != "R&D Nurse" || j.UserState != model.StateSaved || j.Closed {
		t.Errorf("jobs %d, job %q state %q closed %v (%v)", s.Jobs, j.Title, j.UserState, j.Closed, err)
	}
}
