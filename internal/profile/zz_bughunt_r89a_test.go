package profile

import "testing"

// A CV in German names a Turkish training hospital ("Eğitim ve Araştırma Hastanesi"), or
// one in Portuguese a night shift ("noturno"): that says nothing about its grades.
func TestR89AGradeOfAForeignCV(t *testing.T) {
	for _, c := range []struct {
		name, cv, grade string
		gpa             float64
	}{
		{"control: Turkish CV", "Deniz Ornek\nEğitim\nEge Üniversitesi, Hemşirelik, 2018 – 2022, Mezuniyet: 2,3\nDeneyim: Ege Hastanesi, Hemşire", "2.3", 2.3},
		{"control: German CV, German hospital", "Deniz Ornek\nAusbildung\nEge Üniversitesi, Krankenpflege, 2018 – 2022, Abschlussnote: 2,3\nBerufserfahrung: Klinikum Nord, Krankenpflegerin", "2.3", 0},
		{"German CV, Turkish training hospital", "Deniz Ornek\nAusbildung\nEge Üniversitesi, Krankenpflege, 2018 – 2022, Abschlussnote: 2,3\nBerufserfahrung: İzmir Tepecik Eğitim ve Araştırma Hastanesi, Krankenpflegerin", "2.3", 0},
		{"German CV, Eğitim Fakültesi", "Deniz Ornek\nAusbildung\nEge Üniversitesi, Eğitim Fakültesi, Lehramt, 2018 – 2022, Note: 2,3\nBerufserfahrung: Grundschule Nord, Lehrerin", "2.3", 0},
		{"Spanish CV, ganó", "Deniz Ornek\nFormación\nEge Üniversitesi, Enfermería, 2018 – 2022, Promedio: 3,8\nExperiencia: Hospital Norte, enfermera; su equipo ganó un premio", "3.8", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, next, prop, err := bhImport(t, c.cv, `{"education":[{"school":"Ege Üniversitesi","gpa":`+c.grade+`,"gpa_scale":null,"quote":"Ege Üniversitesi"}]}`)
			if err != nil || len(next.Education) != 1 {
				t.Fatalf("%v %+v", err, prop)
			}
			if e := next.Education[0]; e.GPA != c.gpa {
				t.Errorf("grade %v scale %v, want %v; shown as %q", e.GPA, e.GPAScale, c.gpa, prop.Changes[0].Lines)
			}
		})
	}
}
