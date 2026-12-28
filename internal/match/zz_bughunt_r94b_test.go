package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Gießen and Giessen are one town: the job there is not excluded for its spelling.
func TestBughuntR94BWantedTownWithSharpS(t *testing.T) {
	for _, c := range []struct {
		want, town string
		fail       bool
	}{
		{"Giessen", "Gießen", false},
		{"Gießen", "Giessen", false},
		{"Gießen", "GIESSEN", false},
		// Controls: right today.
		{"Gießen", "Gießen", false},
		{"Giessen", "Giessen", false},
		{"Koln", "Köln", false},
		{"Gießen", "Kassel", true},
	} {
		p := &profile.Profile{}
		p.Basics.Country = "DE"
		p.Preferences.Cities = []string{c.want}
		// The town as the reading of the posting stores it.
		j := model.Job{Title: "Pflegefachkraft", City: c.town, LocationText: c.town, Country: "DE", Remote: model.RemoteOnsite}
		if v, why := checkLocation(p, j); (v == fail) != c.fail {
			t.Errorf("wants %s, posting in %q: %v %q", c.want, c.town, v, why)
		}
	}
}
