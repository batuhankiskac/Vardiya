package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Luxembourg, Hong Kong and Monaco are cities too.
func TestBughuntR48CityThatIsACountry(t *testing.T) {
	for _, c := range []struct{ want, loc, cityHint string }{
		{"Hong Kong", "Hong Kong", "Hong Kong"},            // control
		{"Luxembourg / Brussels", "Brussels, Belgium", ""}, // control
		{"Luxembourg / Brussels", "Luxembourg", "Luxembourg"},
		{"Luxembourg, Luxembourg", "Luxembourg", "Luxembourg"},
		{"Hong Kong / Singapore", "Hong Kong", "Hong Kong"},
	} {
		p := &profile.Profile{Basics: profile.Basics{Country: "TR"}, Preferences: profile.Preferences{Cities: []string{c.want}}}
		j := model.Job{Title: "Accountant", LocationText: c.loc}
		j.City, j.Country = contract.ResolvePlace(c.loc, c.cityHint, "")
		if v, why := checkLocation(p, j); v != pass {
			t.Errorf("wanted city %q, job in %q: verdict %d (%s), want pass", c.want, c.loc, v, why)
		}
	}
}
