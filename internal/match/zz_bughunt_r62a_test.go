package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// All that follows "tercihen" is dropped: also other groups who may apply. The years
// before it then exclude them.
func TestR62AGroupsAfterThePreferredOne(t *testing.T) {
	for _, c := range []struct {
		req  string
		year int
		out  bool
	}{
		{"3. sınıf, 4. sınıf", 3, false},                 // control
		{"4. sınıf öğrencisi", 3, true},                  // control
		{"4. sınıf, tercihen mühendislik", 3, true},      // control
		{"Tüm sınıflar, tercihen 3, 4. sınıf", 3, false}, // control: R61A-1
		{"4. sınıf (tercihen), 3. sınıf", 3, false},
		{"4. sınıf (tercihen) veya 3. sınıf", 3, false},
		{"4. sınıf öğrencisi (tercihen Endüstri Mühendisliği), 3. sınıf öğrencisi", 3, false},
		{"Son sınıf (tercihen mühendislik), 3. sınıf", 3, false},
		{"Yüksek lisans öğrencisi (tercihen), 4. sınıf öğrencisi", 4, false},
	} {
		if got, why := r58bClass(c.req, c.year); (got == fail) != c.out {
			t.Errorf("%q, a student of year %d: verdict %v (%s), want excluded %v", c.req, c.year, got, why, c.out)
		}
	}
}

// The clause that says who may apply ("hazırlık hariç tüm ...") is dropped, and a year
// named beside it excludes all others.
func TestR62AAllButOneGroupBesideAYear(t *testing.T) {
	for _, c := range []struct {
		req  string
		year int
		out  bool
	}{
		{"Hazırlık hariç tüm lisans öğrencileri", 2, false},                      // control
		{"3. ve 4. sınıf öğrencileri, yüksek lisans öğrencileri hariç", 1, true}, // control: R61A-1
		{"3. veya 4. sınıf, disiplin cezası olmayan öğrenciler", 1, true},        // control: R61A-1
		{"Hazırlık hariç tüm lisans öğrencileri, 4. sınıflar öncelikli", 2, false},
		{"Hazırlık hariç tüm öğrenciler, özellikle son sınıf", 2, false},
		{"Yaz stajı için 3. sınıf, uzun dönem için hazırlık hariç tüm sınıflar", 2, false},
	} {
		if got, why := r58bClass(c.req, c.year); (got == fail) != c.out {
			t.Errorf("%q, a student of year %d: verdict %v (%s), want excluded %v", c.req, c.year, got, why, c.out)
		}
	}
}

// Only the first city of a posting is looked up in the wanted part of a country.
func TestR62APostingWithSeveralCities(t *testing.T) {
	for _, c := range []struct {
		place, city, cc, loc string
		out                  bool
	}{
		{"Glasgow", "London", "GB", "London / Glasgow, UK", false},         // control: a city
		{"Scotland", "Glasgow", "GB", "Glasgow / London, UK", false},       // control: the first one
		{"Scotland", "London", "GB", "London / Manchester, UK", true},      // control
		{"Scotland", "Aberdeen", "US", "Aberdeen, South Dakota, US", true}, // control: R61A-4
		{"KKTC", "İstanbul", "TR", "Girne Cad., Maltepe, İstanbul", true},  // control: R61A-4
		{"Scotland", "London", "GB", "London / Glasgow, UK", false},
		{"Scotland", "Birmingham", "GB", "Birmingham, London, Glasgow, UK", false},
		{"KKTC", "Limassol", "CY", "Limasol / Girne, Kıbrıs", false},
	} {
		p := profile.New()
		p.Preferences.Cities = []string{c.place}
		if got, why := checkLocation(p, model.Job{City: c.city, Country: c.cc, LocationText: c.loc, Remote: model.RemoteOnsite}); (got == fail) != c.out {
			t.Errorf("wanted %s, job in %q: verdict %v (%s), want excluded %v", c.place, c.loc, got, why, c.out)
		}
	}
}

// Neighbours of "Scotland, UK": the country first, in brackets, or a list.
func TestR62AOtherWaysToNameAPart(t *testing.T) {
	for _, c := range []struct{ place, city, cc, loc string }{
		{"İskoçya", "Glasgow", "GB", "Glasgow, UK"},       // control
		{"KKTC (Kıbrıs)", "Girne", "CY", "Girne, Kıbrıs"}, // control
		{"Kıbrıs (KKTC)", "Girne", "CY", "Girne, Kıbrıs"},
		{"Birleşik Krallık / İskoçya", "Glasgow", "GB", "Glasgow, UK"},
		{"Scotland / Wales", "Cardiff", "GB", "Cardiff, UK"},
		{"Scotland (hibrit)", "Glasgow", "GB", "Glasgow, UK"},
	} {
		p := profile.New()
		p.Preferences.Cities = []string{c.place}
		if got, why := checkLocation(p, model.Job{City: c.city, Country: c.cc, LocationText: c.loc, Remote: model.RemoteOnsite}); got == fail {
			t.Errorf("wanted %s, job in %q: excluded (%s)", c.place, c.loc, why)
		}
	}
}
