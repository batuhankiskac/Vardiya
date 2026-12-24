package store

import (
	"context"
	"fmt"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The "remote" place filter shows what somebody in the home country can apply
// to; the code of a country is not looked for inside other words.
func TestBughuntR28BRemoteOpenToHomeCountry(t *testing.T) {
	ctx := context.Background()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	places := []struct{ loc, country string }{
		{"Remote - United States", "US"},
		{"Remote - Germany, Austria", "DE"},
		{"Remote (Canada, US)", "CA"},
		{"Remote - US, UK", "US"},
		{"Remote - Australia", "AU"},
		{"Remote - Germany", "DE"},
	}
	var jobs []model.Job
	for i, p := range places {
		jobs = append(jobs, model.Job{Source: model.ATSManual, SourceID: fmt.Sprint(i), Title: p.loc, Company: "X", CompanySlug: "x",
			CanonicalKey: fmt.Sprintf("x|%d|", i), LocationText: p.loc, Country: p.country, Remote: model.RemoteRemote})
	}
	if _, _, err := s.UpsertJobs(ctx, "2026-12-01T00:00:00Z", jobs); err != nil {
		t.Fatal(err)
	}
	for home, want := range map[string]string{
		"AT": "[Remote - Germany, Austria]",
		"US": "[Remote - United States Remote (Canada, US) Remote - US, UK]",
		"UK": "[Remote - US, UK]",
		"TR": "[]",
	} {
		ids, err := s.JobIDs(ctx, model.JobFilter{Places: []string{PlaceRemote}, HomeCountry: home}, 0)
		if err != nil {
			t.Fatal(err)
		}
		in := map[int64]bool{}
		for _, id := range ids {
			in[id] = true
		}
		got := []string{}
		for i := range places {
			if in[int64(i+1)] {
				got = append(got, places[i].loc)
			}
		}
		if fmt.Sprint(got) != want {
			t.Errorf("%s: %v, want %s", home, got, want)
		}
	}
}
