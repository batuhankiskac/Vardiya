package profile

import "testing"

// A CV of another country states a grade with no scale, or on a scale of its
// own. Without a scale in the CV the grade must not be given one: German 1,7 is
// very good and "1.7/4" is a fail; French 14,5 is out of 20, not of 100.
func TestBughuntR87BGradeScale(t *testing.T) {
	for name, c := range map[string]struct {
		cv, quote, reply string
		gpa, scale       float64 // scale 0 is shown and printed as 4
	}{
		"German 1,7":              {"Ausbildung\nUniversität Köln, Pflegewissenschaft, Bachelor, 2018 – 2022, Note: 1,7\nSprachen: Deutsch, Englisch", "Universität Köln, Pflegewissenschaft", `"gpa":1.7,"gpa_scale":null`, 0, 0},
		"French 14,5":             {"Formation\nUniversité de Lyon, Soins infirmiers, Licence, 2018 – 2022, Moyenne : 14,5\nLangues : français, anglais", "Université de Lyon, Soins infirmiers", `"gpa":14.5,"gpa_scale":null`, 0, 0},
		"control: French 14,5/20": {"Formation\nUniversité de Lyon, Soins infirmiers, Licence, 2018 – 2022, Moyenne : 14,5/20\nLangues : français, anglais", "Université de Lyon, Soins infirmiers", `"gpa":14.5,"gpa_scale":20`, 14.5, 20},
		"control: Turkish 3,42/4": {"Eğitim\nEge Üniversitesi, Hemşirelik, Lisans, 2018 – 2022, GNO: 3,42 / 4\nDiller: Türkçe, İngilizce", "Ege Üniversitesi, Hemşirelik", `"gpa":3.42,"gpa_scale":4`, 3.42, 4},
		"control: Turkish 3,20":   {"Eğitim\nEge Üniversitesi, Hemşirelik, Lisans, 2018 – 2022, GNO: 3,20\nDiller: Türkçe, İngilizce", "Ege Üniversitesi, Hemşirelik", `"gpa":3.2,"gpa_scale":null`, 3.2, 0},
		"control: Turkish 85":     {"Eğitim\nEge Üniversitesi, Hemşirelik, Lisans, 2018 – 2022, Not ortalaması: 85\nDiller: Türkçe, İngilizce", "Ege Üniversitesi, Hemşirelik", `"gpa":85,"gpa_scale":null`, 85, 100},
	} {
		t.Run(name, func(t *testing.T) {
			school := c.quote[:len(c.quote)-len(after(c.quote))]
			_, next, prop, err := bhImport(t, c.cv, `{"education":[{"school":"`+school+`",`+c.reply+`,"quote":"`+c.quote+`"}]}`)
			if err != nil || len(next.Education) != 1 {
				t.Fatalf("%v %+v", err, prop)
			}
			if e := next.Education[0]; e.GPA != c.gpa || e.GPAScale != c.scale {
				t.Errorf("grade %v scale %v, want %v scale %v; shown: %q", e.GPA, e.GPAScale, c.gpa, c.scale, prop.Changes[0].Lines)
			}
		})
	}
}

func after(q string) string {
	for i, r := range q {
		if r == ',' {
			return q[i:]
		}
	}
	return ""
}

// The CV says mother tongue in its own language.
func TestBughuntR87BMotherTongue(t *testing.T) {
	for name, c := range map[string]struct{ line, lang, want string }{
		"German":                 {"Deutsch – Muttersprache", "Deutsch", "native"},
		"French":                 {"Français : langue maternelle", "Français", "native"},
		"Spanish":                {"Español: lengua materna", "Español", "native"},
		"control: Turkish":       {"Türkçe: ana dil", "Türkçe", "native"},
		"control: English":       {"English: native speaker", "English", "native"},
		"control: only fließend": {"Deutsch – fließend", "Deutsch", ""},
	} {
		t.Run(name, func(t *testing.T) {
			cv := "Deniz Ornek\nEge Klinik, 2018 – 2022, Station 4, Nachtdienst und Tagdienst\n" + c.line
			_, next, prop, err := bhImport(t, cv, `{"languages":[{"language":"`+c.lang+`","level":"native","quote":"`+c.line+`"}]}`)
			if err != nil || len(next.Languages) != 1 {
				t.Fatalf("%v %+v", err, prop)
			}
			if next.Languages[0].Level != c.want {
				t.Errorf("level %q, want %q", next.Languages[0].Level, c.want)
			}
		})
	}
}
