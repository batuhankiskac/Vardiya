package collect

import (
	"github.com/batuhankiskac/vardiya/internal/contract"
	"testing"
)

// Round 21: a two-letter country, or one beside the work mode, was not read, so
// a remote job open to US residents only passed the filter for foreign remote.
func TestBughuntR21BCountryBesideRemote(t *testing.T) {
	for loc, want := range map[string]string{
		"Remote (US)": "US", "Remote - US": "US", "US Remote": "US", "Remote, UK": "GB", "Remote (TR)": "TR",
		"Remote in Canada": "CA", "Remote Germany": "DE", "Leeds, UK": "GB", "Boise, ID, US": "US",
		"Remote (EU)": "", "Remote": "", "Remote, Europe": "", "Remote - CA": "",
	} {
		if _, got := contract.ResolvePlace(loc, "", ""); got != want {
			t.Errorf("%q: country %q, want %q", loc, got, want)
		}
	}
}
