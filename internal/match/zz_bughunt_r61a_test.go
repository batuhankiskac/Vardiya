// file: internal/match/zz_bughunt_r61a_test.go
package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The part with "tercihen" is cut at a comma inside the list of years, so the rest
// of the preferred years excludes the first of them.
func TestR61APreferredYearsWithAComma(t *testing.T) {
	for _, c := range []struct {
		req  string
		year int
		want verdict
	}{
		{"3, 4. sınıf öğrencileri", 3, pass},                  // control
		{"3, 4. sınıf öğrencileri", 2, fail},                  // control
		{"Tüm sınıflar, tercihen 3. ve 4. sınıf", 3, unknown}, // control
		{"Tercihen 3, 4. sınıf öğrencileri", 3, unknown},      // was: pass
		{"Tercih edilen: 3, 4. sınıf", 3, unknown},            // was: pass
		{"Üniversite öğrencisi, tercihen 2, 3, 4. sınıf", 2, unknown},
		{"Tercihen son sınıf, yüksek lisans öğrencileri", 4, unknown}, // was: pass
		{"Tercihen son sınıf (4. sınıf) öğrencileri", 3, unknown},
	} {
		if got, why := r58bClass(c.req, c.year); got == fail && c.want != fail || got != fail && c.want == fail {
			t.Errorf("%q, a student of year %d: verdict %v (%s), want %v", c.req, c.year, got, why, c.want)
		}
	}
}

// classOpen keeps the part with "hariç" also when it names who may not apply, and
// the class years beside it are not read any more.
func TestR61AYearsBesideAnotherGroupLeftOut(t *testing.T) {
	for _, req := range []string{
		"3. ve 4. sınıf öğrencileri, hazırlık hariç", // control
		"3. ve 4. sınıf öğrencileri, yüksek lisans öğrencileri hariç",
		"3-4. sınıf, açık öğretim öğrencileri hariç",
		"3. veya 4. sınıf, disiplin cezası olmayan öğrenciler",
	} {
		if got, why := r58bClass(req, 1); got != fail {
			t.Errorf("%q, a student of year 1: verdict %v (%s), want %v", req, got, why, fail)
		}
	}
}

// Only the English names of the parts and "KKTC" are known, and only alone.
func TestR61AOtherNamesOfAPartOfACountry(t *testing.T) {
	for _, c := range []struct {
		place, city, cc, loc string
		excluded             bool
	}{
		{"Scotland", "Glasgow", "GB", "Glasgow, UK", false}, // control
		{"KKTC", "Girne", "CY", "Girne, Kıbrıs", false},     // control
		{"Scotland", "London", "GB", "London, UK", true},    // control
		{"Scotland, UK", "Glasgow", "GB", "Glasgow, UK", false},
		{"İskoçya", "Glasgow", "GB", "Glasgow, UK", false},
		{"Kuzey Kıbrıs", "Girne", "CY", "Girne, Kıbrıs", false},
		{"Kuzey Kıbrıs Türk Cumhuriyeti", "Lefkoşa", "CY", "Lefkoşa, Kıbrıs", false},
		// and the cities of a part are looked for in every country
		{"KKTC", "Aksaray", "TR", "Güzelyurt, Aksaray", true},
		{"KKTC", "İstanbul", "TR", "Girne Cad., Maltepe, İstanbul", true},
		{"Scotland", "Aberdeen", "US", "Aberdeen, South Dakota, US", true},
	} {
		p := profile.New()
		p.Preferences.Cities = []string{c.place}
		j := model.Job{City: c.city, Country: c.cc, LocationText: c.loc, Remote: model.RemoteOnsite}
		if got, why := checkLocation(p, j); (got == fail) != c.excluded {
			t.Errorf("wanted %s, job in %q: verdict %v (%s), want excluded %v", c.place, c.loc, got, why, c.excluded)
		}
	}
}
