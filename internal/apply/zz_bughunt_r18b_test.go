package apply

import "testing"

// Wrong in both versions: the Turkish suffix in "2024'ten" is read as the
// English number ten, and "1 yıl" has no support in "one year" / "bir yıl".
func TestBughuntR18BNumberWords(t *testing.T) {
	lx := NewLexicon(nil)
	for _, c := range [][2]string{
		{"Eylül 2024 - Haziran 2025", "Eylül 2024'ten Haziran 2025'e kadar çalıştım."},
		{"2023 yılında başladı.", "2023'ten beri bu alanda çalışıyorum."},
		{"Worked for one year.", "1 yıl çalıştım."},
		{"Bir yıl çalıştı.", "Worked for 1 year."},
	} {
		for _, f := range Check(lx, c[1], Corpus{Source: []string{c[0]}, Profile: []string{c[0]}}) {
			if f.Kind == FlagNumber {
				t.Errorf("%q from %q: number %q flagged (%s)", c[1], c[0], f.Term, f.Severity)
			}
		}
	}
}
