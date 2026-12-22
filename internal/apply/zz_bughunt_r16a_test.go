package apply

import "testing"

func r16aErrors(t *testing.T, rows ...[2]string) {
	t.Helper()
	for _, c := range rows {
		p := r15cProfile(t, c[0], "role_categories: [operations-logistics]")
		for _, f := range BulletFlags(p, NewLexicon(p), Bullet{FactID: "exp.x.b1", Text: c[1]}) {
			if f.Kind == FlagNumber && f.Severity == SevError {
				t.Errorf("%q -> %q: %+v", c[0], c[1], f)
			}
		}
	}
}

// Regression of AP-25: English "on" and "one" and "bin" join as Turkish numbers.
func TestBughuntR16AEnglishWordsInCompound(t *testing.T) {
	r16aErrors(t,
		[2]string{"Made 100 on-site visits.", "Made one hundred on-site visits."},
		[2]string{"Held 20 one-on-one coaching sessions.", "Held twenty one-on-one coaching sessions."},
		[2]string{"Trained new staff.", "Trained new staff on bin locations."})
}

// The other direction: 2000 is not what the profile says.
func TestBughuntR16ATwoBinGrounds2000(t *testing.T) {
	if g := groundNumbers("Managed two bin locations."); g["2000"] || !g["2"] {
		t.Errorf("got %v, want 2", g)
	}
}

// Regression of AP-21: a year before a dash is taken for a percentage.
func TestBughuntR16AYearBeforePercent(t *testing.T) {
	r16aErrors(t, [2]string{"In 2023 - 40% fewer errors.", "Cut errors by 40% in 2023."})
}

// AP-21 is still open for percentages wholly in words.
func TestBughuntR16APercentInWords(t *testing.T) {
	r16aErrors(t,
		[2]string{"Hatayı yüzde kırk azalttı.", "Reduced errors by 40%."},
		[2]string{"Cut errors by 40%.", "Cut errors by forty percent."})
}
