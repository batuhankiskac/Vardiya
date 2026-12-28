package profile

import "testing"

// A Turkish employer or course at the start of a line does not make a German or English CV
// a Turkish one: its grade has no scale of 4.
func TestR91ATurkishPlaceInForeignCV(t *testing.T) {
	for _, c := range []struct {
		line string
		want float64
	}{
		{"Eğitim ve Araştırma Hastanesi, Ankara, Krankenpfleger, 2019 – 2022", 0}, // controls
		{"Eğitim Bilimleri Enstitüsü, Ankara, 2019 – 2022", 0},
		{"Deneyim: Ege Hastanesi, 2019 – 2022", 2.3},
		{"Eğitim Koleji, Istanbul, Englischlehrerin, 2019 – 2022", 0},
		{"Eğitim Sen, Ankara, Juristin, 2019 – 2022", 0},
		{"Eğitim Yönetimi (Educational Administration), Ege University, 2019 – 2022", 0},
		{"Deneyim Akademi, Istanbul, Trainerin, 2019 – 2022", 0},
	} {
		cv := "Deniz Örnek\nBerufserfahrung\n" + c.line + "\nAusbildung\nUniversität Köln, Pädagogik, 2014 – 2018, Abschlussnote 2,3\nSprachen: Deutsch, Türkisch"
		_, next, prop, err := bhImport(t, cv, `{"education":[{"school":"Universität Köln","gpa":2.3,"gpa_scale":null,"quote":"Universität Köln"}]}`)
		if err != nil || len(next.Education) != 1 {
			t.Fatalf("%v %+v", err, prop)
		}
		if g := next.Education[0].GPA; g != c.want {
			t.Errorf("%s: %v, want %v", c.line, g, c.want)
		}
	}
}
