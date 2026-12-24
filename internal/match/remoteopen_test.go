package match

import (
	"context"
	"fmt"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The "remote open to the home country" rule has two implementations: the
// match hard filter (remoteRestrictedAbroad) and the store's "remote" place
// filter (remoteOpenSQL). Both derive their words from model (RemoteOpenTerms
// and RemoteTimezoneTerms); this test runs the same postings through both
// sides and demands agreement, so the two can never drift apart again. The
// time-zone wording clause was missing on the store side until it was derived
// from model.RemoteTimezoneTerms: a posting like "Remote - UTC+0 to +3" was
// passed by the match filter but hidden by the store's remote place filter.
func TestRemoteOpenRuleBothSidesAgree(t *testing.T) {
	ctx := context.Background()
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	postings := []struct{ loc, country string }{
		{"Remote - UTC+0 to +3", "DE"},            // time-zone wording: open beyond one country
		{"Remote - GMT+2", "US"},                  // ditto
		{"Remote - CET", "DE"},                    // ditto
		{"Remote - India", "IN"},                  // one foreign country: restricted
		{"Remote - Indiana, United States", "US"}, // "india" inside "Indiana" is not the country
		{"Remote (India, Singapore)", "SG"},       // names India as a whole word: open for IN
		{"Remote - United States", "US"},          // one foreign country: restricted
		{"Remote, Worldwide", "US"},               // worldwide wording: open everywhere
		{"Remote - Türkiye", "DE"},                // home country named: open for TR
		{"Remote - Germany", "DE"},                // open for DE, restricted elsewhere
		{"Remote - DACH", "DE"},                   // open for AT/DE/CH, restricted for FR/TR
		{"Remote", ""},                            // no country: open
		{"Remote", "TR"},                          // the home country itself: open for TR
	}
	var jobs []model.Job
	for i, p := range postings {
		jobs = append(jobs, model.Job{Source: model.ATSManual, SourceID: fmt.Sprint(i), Title: p.loc, Company: "X", CompanySlug: "x",
			CanonicalKey: fmt.Sprintf("x|%d|", i), LocationText: p.loc, Country: p.country, Remote: model.RemoteRemote})
	}
	ids, _, err := s.UpsertJobs(ctx, "2026-12-01T00:00:00Z", jobs)
	if err != nil {
		t.Fatal(err)
	}
	for _, home := range []string{"TR", "DE", "AT", "FR", "IN", "US"} {
		got, err := s.JobIDs(ctx, model.JobFilter{Places: []string{store.PlaceRemote}, HomeCountry: home}, 0)
		if err != nil {
			t.Fatal(err)
		}
		inStore := map[int64]bool{}
		for _, id := range got {
			inStore[id] = true
		}
		for i, p := range postings {
			j := model.Job{Remote: model.RemoteRemote, Country: p.country, LocationText: p.loc}
			restricted := remoteRestrictedAbroad(j, home)
			if inStore[ids[i]] == restricted {
				t.Errorf("home %s, %q (%s): match restricted=%v but store remote filter present=%v",
					home, p.loc, p.country, restricted, inStore[ids[i]])
			}
		}
	}
}

// A remote posting phrased by time zone rather than a country is open beyond
// one country: it must not be held against a user living elsewhere (the rule
// exists because a live autopilot run scored an India-only intern at 80).
func TestRemoteRestrictedAbroadTimezoneWording(t *testing.T) {
	for _, loc := range []string{"Remote - UTC+0 to +3", "Remote (GMT+2)", "Remote - CET", "Remote, timezone flexible"} {
		j := model.Job{Remote: model.RemoteRemote, Country: "DE", LocationText: loc}
		if remoteRestrictedAbroad(j, "TR") {
			t.Errorf("%q: time-zone wording read as restricted to one country", loc)
		}
	}
	// Without the time-zone wording the same foreign country restricts.
	j := model.Job{Remote: model.RemoteRemote, Country: "DE", LocationText: "Remote - Germany"}
	if !remoteRestrictedAbroad(j, "TR") {
		t.Error("Remote - Germany must stay restricted for a TR user")
	}
}
