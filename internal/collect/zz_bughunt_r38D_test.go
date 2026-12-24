package collect

import (
	"github.com/batuhankiskac/vardiya/internal/contract"
	"testing"
)

// München and Wien were known, Köln was not: the job had no city and the
// wizard did not propose Germany for a CV from Köln.
func TestBughuntR38DKoln(t *testing.T) {
	for _, tc := range []struct{ loc, city, country string }{
		{"Köln", "Cologne", "DE"}, {"Köln, Germany", "Cologne", "DE"}, {"50667 Köln", "Cologne", "DE"}, {"KOELN", "", ""},
		{"Neukölln", "", ""}, {"Kolnik", "", ""}, {"München", "Munich", "DE"}, {"İzmir", "İzmir", "TR"},
	} {
		if city, country := contract.ResolvePlace(tc.loc, "", ""); city != tc.city || country != tc.country {
			t.Errorf("%s: %q %q, want %q %q", tc.loc, city, country, tc.city, tc.country)
		}
	}
}
