package quality

import "testing"

// The S of "M&S A.Ş." belongs to the name, that of "S.A.S." to the legal form.
func TestR93ALetterBeforeTheLegalForm(t *testing.T) {
	for name, want := range map[string]string{
		"M&S": "m s", "M&S Ltd": "m s", "M&A A.Ş.": "m a", "Acme S.A.S.": "acme", "Acme A.Ş.": "acme", // controls
		"M&S A.Ş.": "m s", "B&S A.Ş.": "b s", "Tekno-S A.Ş.": "tekno s",
	} {
		if got := CompanyName(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}
