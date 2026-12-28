// file: internal/sources/zz_bughunt_r54a_test.go
package sources

import (
	"html"
	"testing"
)

// Pay that does not begin with a sign or with "150k" is pay too.
func TestR54AHNPayInOtherForms(t *testing.T) {
	for _, c := range [][2]string{
		{"Acme | $120k-$160k | Remote", "Open roles"},                          // control
		{"Acme | $150k DOE | Remote", "Open roles"},                            // control
		{"Acme | Accounting for dentists | Remote", "Accounting for dentists"}, // control
		{"Acme | 120-150k EUR | Remote", "Open roles"},
		{"Acme | EUR 70-90k | Berlin", "Open roles"},
		{"Acme | USD 150k-200k | Remote", "Open roles"},
		{"Acme | CAD $120k-150k | Remote", "Open roles"},
		{"Acme | 120,000 - 150,000 USD | Remote", "Open roles"},
		{"Acme | 120-160K | Accounting for dentists | Remote", "Accounting for dentists"},
	} {
		if j, ok := ParseHNComment(hnItem{ID: 1, Text: html.EscapeString(c[0])}); !ok || j.Title != c[1] {
			t.Errorf("%q: %v title %q, want %q", c[0], ok, j.Title, c[1])
		}
	}
}
