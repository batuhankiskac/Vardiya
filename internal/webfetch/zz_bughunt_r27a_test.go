package webfetch

import "testing"

func TestBughuntR27AEscapedPlace(t *testing.T) {
	doc := `<script type="application/ld+json">{"@type":"JobPosting","title":"Kasiyer","hiringOrganization":{"name":"A &amp; B"},
	"jobLocation":{"@type":"Place","address":{"addressLocality":"&#304;stanbul","addressRegion":"Be&#351;ikta&#351;","addressCountry":"T&uuml;rkiye"}},"description":"x"}</script>`
	jp := ParseJobPostings(doc)
	if len(jp) != 1 {
		t.Fatal(jp)
	}
	if l := jp[0].Locations[0]; l.City != "İstanbul" || l.Region != "Beşiktaş" || l.Country != "Türkiye" {
		t.Errorf("%+v", l)
	}
}

// WF-19: every place counts, and a place may be plain text.
func TestBughuntR27APlaces(t *testing.T) {
	for _, c := range []struct{ loc, text, city string }{
		{`[{"address":{"addressLocality":"İzmir"}},{"address":{"addressLocality":"Ankara","addressRegion":"Çankaya"}},{"address":{"addressLocality":"İzmir"}}]`, "İzmir / Ankara, Çankaya", "İzmir"},
		{`{"@type":"Place","address":"Levent, İstanbul, Türkiye"}`, "Levent, İstanbul, Türkiye", ""},
		{`"Bursa"`, "Bursa", ""},
		{`{"address":{"addressCountry":"TR"}}`, "TR", ""},
		{`{"@type":"Place"}`, "", ""},
	} {
		jp := ParseJobPostings(`<script type="application/ld+json">{"@type":"JobPosting","title":"Aşçı","jobLocation":` + c.loc + `}</script>`)
		if len(jp) != 1 {
			t.Fatal(c.loc)
		}
		if r := RawFromJobPosting(jp[0], "https://x.test/1", "x"); r.LocationText != c.text || r.CityHint != c.city {
			t.Errorf("%s: %q, city %q", c.loc, r.LocationText, r.CityHint)
		}
	}
	c, ok := ParseCourse(`<script type="application/ld+json">{"@type":"Course","name":"A&amp;B Yetenek","provider":{"name":"A &amp; B"}}</script>`)
	if !ok || c.Name != "A&B Yetenek" || c.OrgName != "A & B" {
		t.Errorf("%+v", c)
	}
}
