package collect

import (
	"github.com/batuhankiskac/vardiya/internal/contract"
	"testing"
)

// Regressions of CO-18: Georgia is a state here, and "New London" is not London.
func TestBughuntR18APlaces(t *testing.T) {
	for _, c := range [][3]string{
		{"Athens, Georgia, United States", "Athens", "US"},
		{"Dublin, Georgia, USA", "Dublin", "US"},
		{"Rome, Georgia, United States", "Rome", "US"},
		{"London, London, Canada", "London", "CA"},
		{"New London, CT, United States", "New London", "US"},
		{"New Berlin, WI, United States", "New Berlin", "US"},
	} {
		if city, cc := contract.ResolvePlace(c[0], "", ""); city != c[1] || cc != c[2] {
			t.Errorf("%s: %s/%s, want %s/%s", c[0], city, cc, c[1], c[2])
		}
	}
}
