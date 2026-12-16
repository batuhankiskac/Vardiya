package textnorm

import "testing"

func TestFold(t *testing.T) {
	cases := map[string]string{
		"İSTANBUL": "istanbul", "Işık": "isik", "MÜHENDİSİ": "muhendisi", "Çağrı Öğün": "cagri ogun", "Intern": "intern",
	}
	for in, want := range cases {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Key("  Backend -- Engineer (Go)! "); got != "backend engineer go" {
		t.Errorf("Key = %q", got)
	}
}
