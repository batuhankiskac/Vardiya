package services

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Without a home country everybody counts as living in Turkey, so the first
// run suggests the country of the CV's city.
func TestBughuntR37CSuggestsHomeCountry(t *testing.T) {
	for city, want := range map[string]string{
		"Berlin": "DE", "Kassel, Germany": "DE", "London": "GB", "Leeds, UK": "GB", "Dallas, Texas, United States": "US",
		"New York, NY": "US", "Baku": "AZ", "İzmir": "TR", "Kassel": "", "": "",
	} {
		p := profile.New()
		p.Basics.Name, p.Basics.City = "Test Person", city
		p.Experience = []profile.Experience{{Company: "Acme", Role: "Nurse", Start: "2020-01"}}
		if got := suggestPrefs(p, time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)).Country; got != want {
			t.Errorf("%q: country %q, want %q", city, got, want)
		}
	}
}
