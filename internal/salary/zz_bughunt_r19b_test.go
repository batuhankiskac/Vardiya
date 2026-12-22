package salary

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func r19Read(s string) string {
	r, ok := Parse(s)
	if !ok {
		return "none"
	}
	out := fmt.Sprint(int64(r.Min))
	if r.Min != float64(int64(r.Min)) {
		out = fmt.Sprint(r.Min)
	}
	if r.Max != r.Min {
		if r.Max == float64(int64(r.Max)) {
			out += fmt.Sprintf("-%d", int64(r.Max))
		} else {
			out += fmt.Sprintf("-%v", r.Max)
		}
	}
	out += " " + r.Currency + " " + r.Period
	if r.Net != nil {
		if *r.Net {
			return out + " net"
		}
		return out + " gross"
	}
	return out
}

// Pay statements with the reading of a careful human. Before round 19, 69 of
// them were read wrong: company money or a perk taken for the pay, the period of
// another amount, two amounts joined to one range.
func TestBughuntR19BPayCorpus(t *testing.T) {
	b, err := os.ReadFile("testdata/pay.txt")
	if err != nil {
		t.Fatal(err)
	}
	n, bad := 0, 0
	for line := range strings.Lines(string(b)) {
		want, text, ok := strings.Cut(strings.TrimSpace(line), "|")
		if !ok || strings.HasPrefix(want, "#") {
			continue
		}
		n++
		if got := r19Read(text); got != want {
			bad++
			t.Errorf("%q read as %s, want %s", text, got, want)
		}
	}
	t.Logf("%d of %d right", n-bad, n)
}
