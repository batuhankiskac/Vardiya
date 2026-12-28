package profile

import (
	"strings"
	"testing"
)

// A Turkish CV with one section that the app knows by its first word.
func TestR92AOneTurkishHeading(t *testing.T) {
	const school = "Ege Üniversitesi, Hemşirelik, 2019 – 2023, 3,2"
	for _, c := range []struct {
		cv   string
		want float64
	}{
		{"Ayşe Örnek|Eğitim|" + school + "|Sertifikalar|İlk Yardım", 3.2}, // controls
		{"Ayşe Örnek|1. Eğitim|" + school + "|2. İş Deneyimi|Hastane", 3.2},
		{"Ayşe Örnek|Berufserfahrung|Eğitim Koleji, Istanbul|Ausbildung|" + school, 0},
		{"Ayşe Örnek|1. Eğitim|" + school + "|2. Staj|Hastane|3. Sertifikalar|İlk Yardım", 3.2},
		{"Ayşe Örnek|Eğitim & Sertifikalar|" + school + "|Stajlar|Hastane", 3.2},
		{"Ayşe Örnek|Eğitim Geçmişim|" + school + "|Stajlar|Hastane", 3.2},
		{"Ayşe Örnek|Eğitim ve Kurslar|" + school + "|Çalışma Hayatı|Hastane", 3.2},
		{"Ayşe Örnek|Akademik Geçmiş|" + school + "|İş Deneyimlerim|Hastane", 3.2},
	} {
		_, next, prop, err := bhImport(t, strings.ReplaceAll(c.cv, "|", "\n"), `{"education":[{"school":"Ege Üniversitesi","gpa":3.2,"gpa_scale":null,"quote":"Ege Üniversitesi"}]}`)
		if err != nil || len(next.Education) != 1 {
			t.Fatalf("%v %+v", err, prop)
		}
		if g := next.Education[0].GPA; g != c.want {
			t.Errorf("%s: %v, want %v", c.cv, g, c.want)
		}
	}
}
