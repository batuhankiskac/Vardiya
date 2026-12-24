package collect

import (
	"github.com/batuhankiskac/vardiya/internal/contract"
	"testing"
)

// Regression of CO-17: the country of the last place goes to the first city.
func TestBughuntR17ASeveralPlaces(t *testing.T) {
	for _, c := range [][3]string{
		{"Istanbul, Turkey or Berlin, Germany", "İstanbul", "TR"},
		{"Istanbul, Turkey, London, United Kingdom", "İstanbul", "TR"},
		{"Istanbul, Berlin, Germany", "İstanbul", "TR"},
		{"Istanbul/Berlin, Germany", "İstanbul", "TR"},
	} {
		if city, cc := contract.ResolvePlace(c[0], "", ""); city != c[1] || cc != c[2] {
			t.Errorf("%q: got %s, %s", c[0], city, cc)
		}
	}
}

func TestBughuntR17AFirstPartIsNoCity(t *testing.T) {
	if city, cc := contract.ResolvePlace("Hybrid, Dublin, OH, United States", "", ""); city != "Dublin" || cc != "US" {
		t.Errorf("got %s, %s", city, cc)
	}
}
