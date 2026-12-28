package match

import (
	"maps"
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestBughuntR16MClassYears(t *testing.T) {
	for s, want := range map[string][]int{
		"3. sınıf":                      {3},
		"3 ve 4. sınıf":                 {3, 4},
		"2-4. sınıf":                    {2, 3, 4},
		"3. sınıf, en az 2.50 ortalama": {3},
		"en az 3. sınıf":                {3, 4, 5, 6, 7},
		"3. sınıf veya 4. sınıf":        {3, 4},
		"1. sınıf hariç":                nil, // names who may not apply
	} {
		years, _, _, _ := ParseClassYears(s)
		if got := slices.Sorted(maps.Keys(years)); !slices.Equal(got, want) {
			t.Errorf("%q: %v want %v", s, got, want)
		}
	}
}

func TestBughuntR16MLanguages(t *testing.T) {
	p := &profile.Profile{Languages: []profile.Language{{Language: "İngilizce", Level: "A2"}}}
	for req, want := range map[string]verdict{
		"Almanca": fail, "Almanca veya Fransızca": fail, "İngilizce / C1": fail, "İngilizce veya Almanca (ileri)": fail, "Türkçe": pass, "İngilizce": pass,
	} {
		if v, d := checkLanguages(p, model.Job{Requirements: model.Requirements{Languages: []string{req}}}); v != want {
			t.Errorf("%q: %v (%s)", req, v, d)
		}
	}
}
