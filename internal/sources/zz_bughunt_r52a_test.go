// file: internal/sources/zz_bughunt_r52a_test.go
package sources

import "testing"

// A role with its pay keeps its name, and a product is no role.
func TestR52HNTitle(t *testing.T) {
	for _, c := range [][2]string{
		{"Acme | Software Engineer | Remote", "Software Engineer"}, // control
		{"Acme | Technical Writer | Remote", "Technical Writer"},   // control
		{"Acme | Customer Success | Remote", "Customer Success"},   // control
		{"Acme | $120k-$150k | Bookkeeper | NYC", "Bookkeeper"},    // control
		{"Acme | Customer Success ($90k-$120k) | Remote", "Customer Success ($90k-$120k)"},
		{"Acme | Node.js | Remote", "Node.js"},
		{"Acme | AI coding assistant | Software Engineer | Remote", "Software Engineer"},
		{"Acme | Open source video editor | Senior Backend Engineer | Berlin", "Senior Backend Engineer"},
	} {
		j, ok := ParseHNComment(hnItem{ID: 1, Text: c[0] + "<p>We are hiring."})
		if !ok || j.Title != c[1] {
			t.Errorf("%q: title %q, want %q", c[0], j.Title, c[1])
		}
	}
}
