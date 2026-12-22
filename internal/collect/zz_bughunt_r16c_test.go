package collect

import "testing"

// The country written in the location loses to the city's best-known country.
func TestBughuntR16CCountryInText(t *testing.T) {
	for loc, want := range map[string]string{
		"Manchester, NH, United States": "US", "Dublin, OH, United States": "US", "Vancouver, WA, United States": "US",
		"Melbourne, FL, United States": "US", "London, Ontario, Canada": "CA", "Porto Alegre, Brazil": "BR",
	} {
		if city, got := ResolvePlace(loc, "", ""); got != want {
			t.Errorf("%q: %s, %s, want country %s", loc, city, got, want)
		}
	}
}
