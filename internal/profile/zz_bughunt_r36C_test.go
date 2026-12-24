package profile

import "testing"

// Version 0.9.2 stored the class as typed. Reading it must not make another
// profile version: every score and package would count as outdated.
func TestBughuntR36CLicenceClassKeepsVersion(t *testing.T) {
	for _, class := range []string{"B sınıfı", "Class B", "B"} {
		p := New()
		p.Licences = []Licence{{ID: "lic.1", Name: "Sürücü belgesi", Class: class}}
		before := MatchVersion(p)
		text, err := Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		q, err := Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		if got := MatchVersion(q); got != before {
			t.Errorf("%q: version %s -> %s", class, before, got)
		}
		if got, want := LicenceText(q.Licences[0]), "Sürücü belgesi, sınıf/class B"; got != want {
			t.Errorf("%q: %q, want %q", class, got, want)
		}
	}
}
