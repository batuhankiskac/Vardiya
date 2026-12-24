package collect

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

func TestBughuntR33CPlace(t *testing.T) {
	for _, c := range []struct{ loc, city, country string }{
		// The feeds write "Remote · <where>".
		{"Remote · USA", "", "US"},
		{"Remote · USA Only", "", "US"},
		{"Remote · UK", "", "GB"},
		{"Remote · Turkey", "", "TR"},
		{"Remote · Germany, Turkey", "", "TR"},
		{"Remote · Worldwide", "", ""},
		{"Remote · Europe", "", ""},
		{"Remote · Anywhere in the World", "", ""},
		{"Ankara · Remote job", "Ankara", "TR"},
		// Towns in North America with the name of a known city.
		{"Dublin, OH", "Dublin", "US"},
		{"Manchester, NH", "Manchester", "US"},
		{"London, ON", "London", "CA"},
		{"Remote - Melbourne, FL", "Melbourne", "US"},
		{"Paris, TX / London, UK", "Paris", "US"},
		{"London, UK / Paris, TX", "London", "GB"},
		{"Milano, MI", "Milan", "IT"},
		{"Madrid, MD", "Madrid", "ES"},
		{"Utrecht, UT", "Utrecht", "NL"},
		{"Berlin, DE", "Berlin", "DE"},
		{"Toronto, CA", "Toronto", "CA"},
		{"Dublin, Ireland", "Dublin", "IE"},
		{"Dublin", "Dublin", "IE"},
		{"London, Ontario or London", "London", "GB"},
	} {
		if city, country := contract.ResolvePlace(c.loc, "", ""); city != c.city || country != c.country {
			t.Errorf("%q = %q %q, want %q %q", c.loc, city, country, c.city, c.country)
		}
	}
}

// One opening listed once per town, in towns Normalize does not know, is one
// job: the other towns must not disappear.
func TestBughuntR33CDedupKeepsPlaces(t *testing.T) {
	co := model.Company{Slug: "a", Name: "A", ATS: model.ATSGreenhouse}
	job := func(id, loc string) model.Job {
		return Normalize(co, sources.RawJob{SourceID: id, URL: "https://a.example/" + id, Title: "Store Manager", LocationText: loc})
	}
	for _, c := range []struct {
		in   []string
		want string
	}{
		{[]string{"Nashville, TN", "Phoenix, AZ", "Nashville, TN"}, "Nashville, TN / Phoenix, AZ"},
		{[]string{"Remote - US", "Remote - Turkey"}, "Remote - US / Remote - Turkey"},
		{[]string{"", "Bolu, Turkey"}, "Bolu, Turkey"},
		{[]string{"Bolu, Turkey", ""}, "Bolu, Turkey"},
		{[]string{"Istanbul, Turkey", "İstanbul", "Istanbul, Türkiye"}, "Istanbul, Turkey"},
		{[]string{"Istanbul / Ankara", "Istanbul / Izmir"}, "Istanbul / Ankara / Izmir"},
	} {
		var jobs []model.Job
		for i, l := range c.in {
			jobs = append(jobs, job(string(rune('1'+i)), l))
		}
		out := Dedup(jobs)
		if len(out) != 1 || out[0].LocationText != c.want || len(out[0].Postings) != len(c.in) {
			t.Errorf("%q: %d jobs, %q, want %q", c.in, len(out), out[0].LocationText, c.want)
		}
	}
}
