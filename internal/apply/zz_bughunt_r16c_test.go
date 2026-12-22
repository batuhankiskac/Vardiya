package apply

import "testing"

func r16cErrors(t *testing.T, master, text string) {
	t.Helper()
	for _, f := range r15cBullet(t, master, text) {
		if f.Kind == FlagNumber && f.Severity == SevError {
			t.Errorf("source %q, text %q: %s", master, text, f.Message)
		}
	}
}

// 13 to 19 are missing from the English number words, and "and" splits a number.
func TestBughuntR16CEnglishTeens(t *testing.T) {
	r16cErrors(t, "Supervised fifteen warehouse workers", "Supervised 15 warehouse workers")
	r16cErrors(t, "Shipped fifteen thousand parcels", "Shipped 15,000 parcels")
	r16cErrors(t, "Trained one hundred and twenty people", "Trained 120 people")
	invented := false
	for _, f := range r15cBullet(t, "Supervised warehouse workers", "Supervised seventeen warehouse workers") {
		invented = invented || f.Kind == FlagNumber
	}
	if !invented {
		t.Error("an invented \"seventeen\" is not flagged")
	}
}

func TestBughuntR16CPercentSpellings(t *testing.T) {
	r16cErrors(t, "Cut the error rate by 40 %", "Cut the error rate by 40%")
	r16cErrors(t, "Cut the error rate by forty percent", "Cut the error rate by 40%")
	r16cErrors(t, "Hata oranını yüzde kırk azalttı", "Hata oranını %40 azalttı")
	r16cErrors(t, "Cut the error rate by 15 to 20 percent", "Cut the error rate by 15-20%")
}

// "200ms" is skipped as a name, so it does not ground "200 ms".
func TestBughuntR16CGluedUnit(t *testing.T) {
	r16cErrors(t, "Cut response time to 200ms", "Cut response time to 200 ms")
	r16cErrors(t, "Drove 300km a day", "Drove 300 km a day")
}

// A word is searched as a prefix in the text but as a whole word in the source.
func TestBughuntR16CInflationAgainstItself(t *testing.T) {
	for _, c := range [][2]string{
		{"Domain expertise in cold chain storage", "Offers expertise in cold chain storage"},
	} {
		for _, f := range r15cBullet(t, c[0], c[1]) {
			if f.Kind == FlagInflation {
				t.Errorf("source %q, text %q: %s", c[0], c[1], f.Message)
			}
		}
	}
}
