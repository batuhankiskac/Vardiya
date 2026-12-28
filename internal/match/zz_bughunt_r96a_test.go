package match

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// A postcode or a short name beside a town does not make "town / Remote" a remote job.
func TestR96APostcodeIsATown(t *testing.T) {
	for _, c := range []struct {
		loc, country, want string
		keep               bool
	}{
		// Controls: right today.
		{"Berlin / Remote", "DE", "Berlin", true},
		{"Berlin (3 Tage) / Remote", "DE", "Berlin", true},
		{"Germany / Remote", "DE", "Berlin", false},
		{"Germany / Remote (100%)", "DE", "Berlin", false},
		{"Remote / DE", "DE", "Berlin", false},

		{"10115 Berlin / Remote", "DE", "Berlin", true},
		{"Berlin 10115 / Remote", "DE", "Berlin", true},
		{"Berlin 40h / Remote", "DE", "Berlin", true},
		{"34000 İstanbul / Uzaktan", "TR", "İstanbul", true},
		{"London EC1A 1BB / Remote", "GB", "London", true},
	} {
		p := &profile.Profile{}
		p.Basics.Country = c.country
		p.Preferences.Cities = []string{c.want} // RemoteOK is off
		j := collect.Normalize(model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSLever},
			sources.RawJob{SourceID: "1", URL: "https://acme.example/1", Title: "Accountant", LocationText: c.loc})
		v, d := checkLocation(p, j)
		if (v != fail) != c.keep {
			t.Errorf("posting in %q (%s, %s): %v %q, want kept %v", c.loc, j.City, j.Remote, v, d, c.keep)
		}
		s, err := store.Open(filepath.Join(t.TempDir(), "x.db"))
		if err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		if _, _, err := s.UpsertJobs(ctx, "2026-12-28T10:00:00Z", []model.Job{j}); err != nil {
			t.Fatal(err)
		}
		got, err := s.ListJobs(ctx, model.JobFilter{Places: []string{c.want}, HomeCountry: c.country}, model.Page{Limit: 5})
		if err != nil {
			t.Fatal(err)
		}
		if (got.Total == 1) != c.keep {
			t.Errorf("inbox, posting in %q: %d jobs, want shown %v", c.loc, got.Total, c.keep)
		}
		s.Close()
	}
}
