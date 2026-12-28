package insights

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The statistics for "my preferences" count the jobs the hard filters pass.
func TestR58BNationwideJobsCount(t *testing.T) {
	prefs := profile.Preferences{Cities: []string{"İzmir"}, RemoteOK: true}
	p := &profile.Profile{Preferences: prefs}
	p.Basics.Country = "TR"
	for _, c := range []struct {
		city, country, remote string
		want                  bool
	}{
		{"Türkiye Geneli", "TR", "", true},
		{"81 il", "", "", true},
		{"İzmir", "TR", "", true}, // controls
		{"", "TR", "", true},
		{"Ankara", "TR", "", false},
	} {
		pass := true
		for _, f := range match.HardFilters(p, model.Job{City: c.city, Country: c.country, Remote: model.Remote(c.remote)}, time.Now()).Failed {
			pass = pass && f.Filter != match.FilterLocation
		}
		got := len(SelectJobs([]store.InsightRow{{ID: 1, City: c.city, Country: c.country, Remote: c.remote}}, ScopePrefs, &prefs, 0)) == 1
		if pass != c.want {
			t.Fatalf("setup %q: filter %v", c.city, pass)
		}
		if got != c.want {
			t.Errorf("%q: counted %v, the hard filter passes %v", c.city, got, pass)
		}
	}
}
