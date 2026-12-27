// file: internal/sources/zz_bughunt_r53a_test.go
package sources

import (
	"html"
	"testing"
)

func r53Titles(t *testing.T, rows [][2]string) {
	t.Helper()
	for _, c := range rows {
		if j, ok := ParseHNComment(hnItem{ID: 1, Text: html.EscapeString(c[0])}); !ok || j.Title != c[1] {
			t.Errorf("%q: %v title %q, want %q", c[0], ok, j.Title, c[1])
		}
	}
}

// Pay with a word behind it is still pay.
func TestR53HNPayIsNoTitle(t *testing.T) {
	r53Titles(t, [][2]string{
		{"Acme | $120k-$160k | Remote", "Open roles"},    // control
		{"Acme | $150k + equity | Remote", "Open roles"}, // control
		{"Acme | Node.js | Remote", "Node.js"},           // control
		{"Acme | $150k DOE | Remote", "Open roles"},
		{"Acme | $120k-$160k + benefits | Berlin", "Open roles"},
		{"Acme | $140K-$180K + bonus | Remote", "Open roles"},
		{"Acme | $50-80 per hour | Remote", "Open roles"},
		{"Acme | $5M seed | Accounting for dentists | Remote", "Accounting for dentists"},
	})
}

// A role may name the product it is about.
func TestR53HNRolesWithProductWords(t *testing.T) {
	r53Titles(t, [][2]string{
		{"Acme | Account Executive, full-time | Remote", "Account Executive, full-time"}, // control
		{"Acme | Video Editor | Remote", "Video Editor"},                                 // control
		{"Acme | Video Editor, full-time | Remote", "Video Editor, full-time"},
		{"Acme | Video Editor (Remote)", "Video Editor (Remote)"},
		{"Acme | Software Sales Executive, London | full-time", "Software Sales Executive, London"},
		{"Acme | Backend Engineer | Video Editor | Remote", "Backend Engineer / Video Editor"},
	})
}
