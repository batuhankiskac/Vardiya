package grounding

import (
	"strings"
	"testing"
)

func TestNumberNormalisation(t *testing.T) {
	norm := func(s string) string {
		var out []string
		for _, n := range NumbersIn(s) {
			out = append(out, n.Norm)
		}
		return strings.Join(out, ",")
	}
	for in, want := range map[string]string{
		"10k users":           "10000",
		"10,000 users":        "10000",
		"10.000 kullanıcı":    "10000",
		"3,5 puan":            "3.5",
		"improved by 40%":     "40%",
		"C++98 and S3 and 3D": "",
		"in 2025":             "2025",
		"three of them":       "3",
		"iki kişi":            "2",
		"2x faster":           "2",
	} {
		if got := norm(in); got != want {
			t.Errorf("numbers(%q) = %q, want %q", in, got, want)
		}
	}
}

// Edge cases of the number reader changed for AP-2, AP-3 and AP-7.
func TestBughuntAPNumbers(t *testing.T) {
	for in, want := range map[string][]string{
		"%40": {"40%"}, "40%": {"40%"}, "% 40": {"40%"}, "50% 40": {"50%", "40"}, "1,5 milyon": {"1500000"}, "1.5M": {"1500000"},
		"12 bin": {"12000"}, "15.07.2025": {"2025"}, "07/2025": {"2025"}, "2025-07-15": {"2025"}, "2019-2021": {"2019", "2021"},
		"3 million": {"3000000"}, "7 kişi": {"7"},
	} {
		var got []string
		for _, n := range NumbersIn(in) {
			got = append(got, n.Norm)
		}
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("NumbersIn(%q) = %v, want %v", in, got, want)
		}
	}
}

// The other direction: 2000 is not what the profile says.
func TestBughuntR16ATwoBinGrounds2000(t *testing.T) {
	if g := GroundNumbers("Managed two bin locations."); g["2000"] || !g["2"] {
		t.Errorf("got %v, want 2", g)
	}
}
