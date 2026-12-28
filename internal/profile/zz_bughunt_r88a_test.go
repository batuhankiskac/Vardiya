package profile

import "testing"

func TestR88AGrades(t *testing.T) {
	for _, c := range []struct {
		name, line, reply string
		gpa, scale        float64
	}{
		{"control: GNO", "GNO: 3,20", `"gpa":3.2,"gpa_scale":null`, 3.2, 0},
		{"control: AGNO", "AGNO: 3,20", `"gpa":3.2,"gpa_scale":null`, 3.2, 0},
		{"control: not ortalamasi", "Not ortalaması: 85", `"gpa":85,"gpa_scale":null`, 85, 100},
		{"control: GPA", "GPA: 3.20", `"gpa":3.2,"gpa_scale":null`, 3.2, 0},
		{"control: diploma notu", "Diploma notu: 85", `"gpa":85,"gpa_scale":null`, 85, 100},
		{"control: GANO with a scale", "GANO: 3,20/4", `"gpa":3.2,"gpa_scale":4`, 3.2, 4},
		{"GANO", "GANO: 3,20", `"gpa":3.2,"gpa_scale":null`, 3.2, 0},
		{"Not Ort.", "Not Ort.: 3,20", `"gpa":3.2,"gpa_scale":null`, 3.2, 0},
		{"Genel Not Ort 85", "Genel Not Ort: 85", `"gpa":85,"gpa_scale":null`, 85, 100},
		{"Derece", "Mezuniyet derecesi: 3,20", `"gpa":3.2,"gpa_scale":null`, 3.2, 0},
		{"Mezuniyet Notum", "Mezuniyet notum 3,20", `"gpa":3.2,"gpa_scale":null`, 3.2, 0},
		{"Not", "Not: 3,20", `"gpa":3.2,"gpa_scale":null`, 3.2, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			cv := "Deniz Ornek\nEğitim\nEge Üniversitesi, Hemşirelik, 2018 – 2022, " + c.line + "\nDeneyim: Ege Hastanesi, Hemşire, 2022 – 2024\nDiller: Türkçe, İngilizce"
			_, next, prop, err := bhImport(t, cv, `{"education":[{"school":"Ege Üniversitesi",`+c.reply+`,"quote":"Ege Üniversitesi, Hemşirelik"}]}`)
			if err != nil || len(next.Education) != 1 {
				t.Fatalf("%v %+v", err, prop)
			}
			if e := next.Education[0]; e.GPA != c.gpa || e.GPAScale != c.scale {
				t.Errorf("grade %v scale %v, want %v scale %v", e.GPA, e.GPAScale, c.gpa, c.scale)
			}
		})
	}
}
