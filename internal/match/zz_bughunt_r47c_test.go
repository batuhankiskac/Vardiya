package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The language filter runs for every job of a run and of "Bugün".
func TestBughuntR47LanguageFilterCompilesNothing(t *testing.T) {
	p := &profile.Profile{Languages: []profile.Language{{Language: "English", Level: "C1"}, {Language: "German", Level: "B1"}}}
	j := model.Job{Requirements: model.Requirements{Languages: []string{"English (fluent)", "German (B1) is a plus"}}}
	if v, d := checkLanguages(p, j); v != pass {
		t.Fatalf("%v %s", v, d)
	}
	if n := testing.AllocsPerRun(50, func() { checkLanguages(p, j) }); n > 300 {
		t.Errorf("%.0f allocations for one job: levelRank compiles its patterns on every call", n)
	}
}

func BenchmarkBughuntR47Languages(b *testing.B) {
	p := &profile.Profile{Languages: []profile.Language{{Language: "English", Level: "C1"}, {Language: "German", Level: "B1"}}}
	j := model.Job{Requirements: model.Requirements{Languages: []string{"English (fluent)", "German (B1) is a plus"}}}
	for range b.N {
		checkLanguages(p, j)
	}
}

// A country the place list does not know: the posting counts as "no city" or as
// open remote work, and is sent to the provider.
func TestBughuntR47ForeignCountryIsFiltered(t *testing.T) {
	p := &profile.Profile{Basics: profile.Basics{Country: "TR"}, Preferences: profile.Preferences{Cities: []string{"İstanbul"}, RemoteOK: true}}
	for loc, mode := range map[string]model.Remote{
		"Remote · U.S.":        model.RemoteRemote, // testdata/remoteok_api.json
		"Remote · Philippines": model.RemoteRemote,
		"Karachi, Pakistan":    model.RemoteUnknown,
		"Remote · India":       model.RemoteRemote, // known country: filtered today
	} {
		j := model.Job{Title: "Accountant", LocationText: loc, Remote: mode}
		j.City, j.Country = contract.ResolvePlace(loc, "", "")
		if v, _ := checkLocation(p, j); v != fail {
			t.Errorf("%s: verdict %d, want fail", loc, v)
		}
	}
}
