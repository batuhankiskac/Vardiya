package grounding

import (
	"maps"
	"testing"
)

func TestBughuntR16MNumbers(t *testing.T) {
	for _, c := range []struct {
		in   string
		word bool
		want []string
	}{
		{"10 bin", false, []string{"10000"}},
		{"10bin adet", false, []string{"10000"}},
		{"500k users", false, []string{"500000"}},
		{"3D ve C++17 ve B2B", false, nil},
		{"%15-20", false, []string{"15", "20"}},
		{"15/06/2025", true, []string{"15", "6", "2025"}},
		{"2025-07-03", true, []string{"2025", "7", "3"}},
		{"on bin ürün", true, []string{"10000"}},
		{"iki yüz bin", true, []string{"200000"}},
		{"yüzde on", true, []string{"10"}},
		{"one hundred twenty-five", true, []string{"125"}},
		{"2. sınıf ve 3. sınıf", false, []string{"2", "3"}},
		{"200.000TL", false, []string{"200000"}},
		{"-20dB", false, []string{"20"}},
	} {
		want := map[string]bool{}
		for _, w := range c.want {
			want[w] = true
		}
		if got := Numbers(c.in, c.word); !maps.Equal(got, want) {
			t.Errorf("%q: %v want %v", c.in, got, want)
		}
	}
}

func TestBughuntR16MWords(t *testing.T) {
	for in, want := range map[string]string{
		"two hundred and three hundred": "200 300", "fifteen hundred": "1500", "one thousand and five": "1005", "nineteen": "19",
		"two and three": "2 3", "hundred and one of": "101", "20 to 40%": "20% 40%", "3 to 5 people": "3 5", "%15 ile 20 kişi": "15% 20",
	} {
		got := ""
		for i, n := range NumbersIn(in) {
			if i > 0 {
				got += " "
			}
			got += n.Norm
		}
		if got != want {
			t.Errorf("%q: %q want %q", in, got, want)
		}
	}
}
