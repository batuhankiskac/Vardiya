package profile

import "testing"

// Headings of Turkish CVs that are not in turkishHeads word for word.
func TestR90ATurkishHeadings(t *testing.T) {
	const ed = "Ege Üniversitesi, Hemşirelik, 2018 – 2022, Mezuniyet: 3,42\n"
	for _, c := range []struct{ name, cv string }{
		{"control: Eğitim", "Deniz Örnek\nEğitim\n" + ed + "Deneyim\nEge Hastanesi, Hemşire, 2022 – 2024"},
		{"Eğitim Bilgisi", "Deniz Örnek\nEĞİTİM BİLGİSİ\n" + ed + "ÇALIŞMA DENEYİMİ\nEge Hastanesi, Hemşire, 2022 – 2024"},
		{"numbers", "Deniz Örnek\n1. Eğitim\n" + ed + "2. Deneyim\nEge Hastanesi, Hemşire, 2022 – 2024"},
		{"roman", "Deniz Örnek\nII. Eğitim\n" + ed + "III. Deneyim\nEge Hastanesi, Hemşire, 2022 – 2024"},
		{"control: icons", "Deniz Örnek\n★ EĞİTİM\n" + ed + "► İŞ DENEYİMİ\nEge Hastanesi, Hemşire"},
		{"control: icon font", "Deniz Örnek\n\uf19d Eğitim\n" + ed},
		{"dash", "Deniz Örnek\nEğitim – " + ed + "Deneyim – Ege Hastanesi, Hemşire, 2022 – 2024"},
		{"same line", "Deniz Örnek\nEğitim          " + ed + "Deneyim         Ege Hastanesi, Hemşire, 2022 – 2024"},
		{"ve", "Deniz Örnek\nEğitim ve Sertifikalar\n" + ed + "İş Deneyimi ve Stajlar\nEge Hastanesi, Hemşire, 2022 – 2024"},
		{"staj", "Deniz Örnek\nEğitim Hayatı\n" + ed + "Staj Deneyimi\nEge Hastanesi, Hemşire\nKişisel Beceriler\nHasta bakımı\nBildiği Diller\nİngilizce"},
		{"two columns", "Deniz Örnek\nEğitim   İletişim\n" + ed + "Deneyim   Beceriler\nEge Hastanesi, Hemşire, 2022 – 2024"},
		{"slash", "Deniz Örnek\nEğitim / Education\n" + ed + "Deneyim / Experience\nEge Hastanesi, Hemşire, 2022 – 2024"},
	} {
		_, next, prop, err := bhImport(t, c.cv, `{"education":[{"school":"Ege Üniversitesi","gpa":3.42,"gpa_scale":null,"quote":"Ege Üniversitesi"}]}`)
		if err != nil || len(next.Education) != 1 {
			t.Fatalf("%v %+v", err, prop)
		}
		if g := next.Education[0].GPA; g != 3.42 {
			t.Errorf("%s: %v, want 3.42", c.name, g)
		}
	}
}
