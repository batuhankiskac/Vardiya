package contract

import "testing"

func TestBughuntR48NewCountryNames(t *testing.T) {
	for _, c := range [][3]string{
		{"Manila, Philippines", "", "PH"},             // control
		{"London, Singapore", "London", "GB"},         // control
		{"Dublin, OH, United States", "Dublin", "US"}, // control
		{"Lebanon, New Hampshire, United States", "", "US"},
		{"Peru, Indiana, USA", "", "US"},
		{"London, Hong Kong", "London", "GB"},
		{"Paris, Luxembourg", "Paris", "FR"},
		{"New York, Hong Kong", "New York", "US"},
	} {
		if city, country := ResolvePlace(c[0], "", ""); city != c[1] || country != c[2] {
			t.Errorf("%q: %q %q, want %q %q", c[0], city, country, c[1], c[2])
		}
	}
}
