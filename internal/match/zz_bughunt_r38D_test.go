package match

import (
	"context"
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// "Stuttgart, Germany" has a known country but no known city: the on-site job
// went to the model for somebody who looks for work in İzmir only.
func TestBughuntR38DOnsiteInOtherCountry(t *testing.T) {
	for _, tc := range []struct {
		cities []string
		loc    string
		want   verdict
	}{
		{[]string{"İzmir"}, "Stuttgart, Germany", fail}, {[]string{"İzmir"}, "Leeds, UK", fail}, {[]string{"İzmir"}, "Germany", fail},
		{[]string{"Kadıköy / İstanbul", "Ankara"}, "Nürnberg, Germany", fail}, {[]string{"Köln"}, "Stuttgart, Austria", fail},
		// the same country, or one of the wanted cities may be there
		{[]string{"Köln"}, "Stuttgart, Germany", unknown}, {[]string{"İzmir", "Berlin"}, "Stuttgart, Germany", unknown},
		{[]string{"İzmir"}, "Türkiye", unknown}, {[]string{"İzmir"}, "", unknown}, {[]string{"İzmir"}, "Bornova", unknown},
		// a wanted place that is not known, and a posting that names the home country too
		{[]string{"Bonn"}, "Stuttgart, Germany", unknown}, {[]string{"İzmir", "Bonn"}, "Stuttgart, Germany", unknown},
		{[]string{"İzmir"}, "Germany / Turkey", unknown}, {[]string{"İzmir"}, "EMEA, Germany", unknown},
		{[]string{"İzmir"}, "Germany or İzmir", pass}, {nil, "Stuttgart, Germany", pass},
	} {
		p := &profile.Profile{}
		p.Preferences.Cities = tc.cities
		j := model.Job{LocationText: tc.loc, Remote: model.RemoteOnsite}
		j.City, j.Country = contract.ResolvePlace(tc.loc, "", "")
		if v, d := checkLocation(p, j); v != tc.want {
			t.Errorf("wants %v, job in %q (%s): %v %q, want %v", tc.cities, tc.loc, j.Country, v, d, tc.want)
		}
	}
}

// "Fits me" hides nothing of what the city filter of the matching accepts.
func TestBughuntR38DListFindsTheSameCities(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.PlaceKeys = PlaceKeys
	jobs := []model.Job{}
	for _, c := range []string{"Cologne", "İstanbul", "Şanlıurfa", "Berlin", "Vancouver"} {
		jobs = append(jobs, model.Job{Source: "lever", CanonicalKey: c, SourceID: c, Company: "Acme", CompanySlug: "acme", Title: "Nurse " + c,
			URL: "https://example.com/" + c, City: c, LocationText: c, DescriptionText: "Nurse wanted in " + c + " for the night shift."})
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-24T08:00:00Z", jobs); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ want, home, city string }{
		{"Köln", "DE", "Cologne"}, {"Cologne", "DE", "Cologne"}, {"Kadıköy / İstanbul", "", "İstanbul"}, {"istanbul", "", "İstanbul"},
		{"İstanbul, Türkiye", "", "İstanbul"}, {"Urfa", "", "Şanlıurfa"}, {"Berlin, Germany", "DE", "Berlin"}, {"Van", "", ""}, {"İzmir", "", ""},
	} {
		l, err := st.ListJobs(ctx, model.JobFilter{Places: []string{tc.want}, HomeCountry: tc.home}, model.Page{Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, j := range l.Items {
			got = append(got, j.City)
		}
		if tc.city == "" && len(got) > 0 || tc.city != "" && !slices.Equal(got, []string{tc.city}) {
			t.Errorf("%q shows %v, want %q", tc.want, got, tc.city)
		}
	}
}
