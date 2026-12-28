package match_test

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// "Fits my profile" with a wanted country and remote work off (fitPreset.ts sends the
// places and "unknown") shows "İstanbul / Remote", which the hard filters let through.
func TestR94AInboxShowsCityOrRemoteOfTheWantedCountry(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		want, loc, home string
		shown           bool
	}{
		// Controls: right today.
		{"İstanbul", "İstanbul / Uzaktan", "TR", true},
		{"Türkiye", "İstanbul", "TR", true},
		{"Türkiye", "İstanbul (Uzaktan)", "TR", false},
		{"Türkiye", "Berlin / Remote", "TR", false},

		{"Türkiye", "İstanbul / Uzaktan", "TR", true},
		{"Germany", "Berlin / Remote", "DE", true},
	} {
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		j := collect.Normalize(model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSLever},
			sources.RawJob{SourceID: "1", URL: "https://acme.example/1", Title: "Accountant", LocationText: tc.loc})
		if _, _, err := st.UpsertJobs(ctx, "2026-12-01T09:00:00Z", []model.Job{j}); err != nil {
			t.Fatal(err)
		}
		l, err := st.ListJobs(ctx, model.JobFilter{Places: []string{tc.want, store.PlaceUnknown}, HomeCountry: tc.home}, model.Page{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if (len(l.Items) == 1) != tc.shown {
			t.Errorf("place filter %q, posting in %q: %d shown", tc.want, tc.loc, len(l.Items))
		}
		p := &profile.Profile{}
		p.Basics.Country = tc.home
		p.Preferences.Cities = []string{tc.want}
		if got := match.HardFilters(p, j, time.Now()); (len(got.Failed) == 0) != tc.shown {
			t.Errorf("hard filters, wants %q, posting in %q: %+v", tc.want, tc.loc, got)
		}
		st.Close()
	}
}
