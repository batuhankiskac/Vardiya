package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// "Manchester" of somebody in the US may be the town in New Hampshire: a posting
// in the US without a known city is not in another country.
func TestBughuntR39ANamesakeCity(t *testing.T) {
	for _, c := range []struct {
		home, city, location, country string
		want                          verdict
	}{
		{"US", "Manchester", "United States", "US", unknown},
		{"US", "Vancouver", "United States", "US", unknown},
		{"CA", "London", "Canada", "CA", unknown},
		{"US", "Manchester, NH", "United States", "US", unknown},
		{"US", "Berlin", "United States", "US", fail},
		{"US", "Boston", "Germany", "DE", fail},
		{"GB", "Manchester", "United States", "US", fail},
		{"TR", "London", "United States", "US", fail},
		{"", "London", "Canada", "CA", fail},
		{"GB", "Manchester", "United Kingdom", "GB", unknown},
	} {
		p := &profile.Profile{}
		p.Basics.Country, p.Preferences.Cities = c.home, []string{c.city}
		if got, _ := checkLocation(p, model.Job{LocationText: c.location, Country: c.country}); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
