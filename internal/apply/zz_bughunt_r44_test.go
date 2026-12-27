package apply

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func apxProfile(bullet string) *profile.Profile {
	p := &profile.Profile{
		Basics:      profile.Basics{Name: "Ayşe Yılmaz", City: "Ankara"},
		Education:   []profile.Education{{School: "Ankara Üniversitesi", Field: "Hemşirelik", Degree: "Lisans", Start: "2013-09", End: "2017-06"}},
		Experience:  []profile.Experience{{Company: "Güven Hastanesi", Role: "Hemşire", Type: "full_time", Start: "2020-05", End: "2024-02", Bullets: []profile.Bullet{{Text: bullet}}}},
		Preferences: profile.Preferences{RoleCategories: []string{"healthcare"}},
	}
	profile.Normalize(p)
	return p
}

// apxErrors are the terms of the red flags of a rewritten bullet.
func apxErrors(master, text string) []string {
	p := apxProfile(master)
	var out []string
	for _, f := range BulletFlags(p, NewLexicon(p), Bullet{FactID: p.Experience[0].Bullets[0].ID, Text: text}) {
		if f.Severity == SevError {
			out = append(out, f.Kind+":"+f.Term)
		}
	}
	return out
}

func apxClean(t *testing.T, rows [][2]string) {
	t.Helper()
	for _, c := range rows {
		if fl := apxErrors(c[0], c[1]); len(fl) > 0 {
			t.Errorf("true: %q -> %q flagged %v", c[0], c[1], fl)
		}
	}
}

func apxFlagged(t *testing.T, rows [][2]string) {
	t.Helper()
	for _, c := range rows {
		if len(apxErrors(c[0], c[1])) == 0 {
			t.Errorf("invented: %q -> %q not flagged", c[0], c[1])
		}
	}
}

func TestR44Apply1TurkishNumberWords(t *testing.T) {
	apxFlagged(t, [][2]string{
		{"Öğrencilere ders verdi", "Yirmiden fazla öğrenciye ders verdi."},
		{"Öğrencilere ders verdi", "Yirmibeş öğrenciye ders verdi."},
		{"Hastalara baktı", "Ellinin üzerinde hastaya baktı."},
	})
	apxClean(t, [][2]string{
		{"Yirmiden fazla öğrenciye ders verdi", "Taught more than 20 students."},
		{"Yirmibeş öğrenciye ders verdi", "Taught 25 students."},
		{"Oniki yataklı serviste çalıştı", "Worked on a 12-bed ward."},
	})
}

func TestR44Apply2MultiplierWords(t *testing.T) {
	apxFlagged(t, [][2]string{
		{"Satışları artırdı", "Doubled sales."},
		{"Satışları artırdı", "Satışları ikiye katladı."},
		{"Satışları artırdı", "Satışları üç katına çıkardı."},
		{"Hastalara baktı", "Cared for hundreds of patients."},
		{"Hastalara baktı", "Yüzlerce hastaya baktı."},
	})
}

func TestR44Apply3Months(t *testing.T) {
	apxClean(t, [][2]string{
		{"Mayıs 2023'te yeni servisi açtı", "Opened the new ward in May 2023."},
		{"Hastalara baktı", "Cared for patients from May 2020 to Feb 2024."},
		{"Eylül 2023'te yeni servisi açtı", "Opened the new ward in Sept 2023."},
		{"Cleaned the stove and the oven", "Ocak ve fırın temizliği yaptı."},
	})
}

func apxLetter(p *profile.Profile, text string) []string {
	var out []string
	for _, f := range LetterFlags(p, model.Job{Title: "Hemşire", Company: "Medicana"}, Letter{Text: text, FactIDs: []string{p.Experience[0].ID}}) {
		if f.Severity == SevError {
			out = append(out, f.Kind+":"+f.Term)
		}
	}
	return out
}

func TestR44Apply4Durations(t *testing.T) {
	p := apxProfile("Hastalara baktı") // 2020-05..2024-02: 3 years 10 months
	p.Experience = append(p.Experience, profile.Experience{Company: "Acıbadem", Role: "Stajyer", Type: "internship", Start: "2017-01", End: "2017-06"})
	profile.Normalize(p)
	for _, s := range []string{
		"Acıbadem'de 6 ay staj yaptım.",
		"I completed a six-month internship at Acıbadem.",
		"I have more than three years of experience.",
		"Üç yılı aşkın deneyimim var, tam olarak 3 yıl 10 ay.",
	} {
		if fl := apxLetter(p, s); len(fl) > 0 {
			t.Errorf("%q flagged %v", s, fl)
		}
	}
	p = apxProfile("Hastalara baktı")
	p.Experience[0].End = "2022-10" // 2.5 years
	if fl := apxLetter(p, "I have two and a half years of experience."); len(fl) > 0 {
		t.Errorf("two and a half years flagged %v", fl)
	}
}

func TestR44Apply5ClassYear(t *testing.T) {
	p := apxProfile("Hastalara baktı")
	p.Education[0].Start, p.Education[0].End, p.Education[0].ClassYear = "", "", 3
	if y, _ := profile.ClassYearAt(p, time.Now()); y != 3 {
		t.Fatal(y)
	}
	if fl := apxLetter(p, "Hemşirelik bölümünde 3. sınıf öğrencisiyim."); len(fl) > 0 {
		t.Errorf("own class year flagged %v", fl)
	}
}

func TestR44Apply6CurrencyAndCountry(t *testing.T) {
	apxClean(t, [][2]string{
		{"50 bin TL bütçe hazırladı", "Prepared a budget of TRY 50,000."},
		{"50 bin dolar bütçe hazırladı", "Prepared a budget of USD 50,000."},
		{"50 bin lira bütçe hazırladı", "50.000 TL bütçe hazırladı."},
		{"Almanya'ya ihracat evraklarını hazırladı", "Prepared export documents for Germany."},
		{"Avrupa seferlerinde tır kullandı", "Drove lorries on routes in Europe."},
		{"Türkiye genelinde dağıtım yaptı", "Made deliveries across Turkey."},
	})
}

func TestR44Apply7NumberFormats(t *testing.T) {
	apxClean(t, [][2]string{
		{"Günde 10 000 paket sevk etti", "Shipped 10,000 parcels a day."},
		{"1.250.000 TL ciro", "Handled revenue of 1,250,000.00."},
		{"2 buçuk milyon paket sevk etti", "Shipped 2.5 million parcels."},
		{"Yarım milyon paket sevk etti", "Shipped 0.5 million parcels."},
	})
}

func TestR44Apply8NoticePeriodLanguage(t *testing.T) {
	p := apxProfile("Hastalara baktı")
	for _, notice := range []string{"hemen", "2 hafta"} { // the examples of the field
		p.Preferences.NoticePeriod = notice
		got := availabilityAnswer(p, model.Job{}, "en", time.Now())
		if strings.Contains(got, notice) {
			t.Errorf("English form answer: %q", got)
		}
	}
}

// What must stay as it was beside the new rules.
func TestR44ApplyBothSides(t *testing.T) {
	apxClean(t, [][2]string{
		{"Satışları ikiye katladı", "Doubled sales."},
		{"Satışları %100 artırdı", "Doubled sales."},
		{"300 hastaya baktı", "Cared for hundreds of patients."},
		{"Depoda çalıştı", "Depoda çalıştı ve besin kontrolü yaptı."},
		{"Müşterilerle ilgilendi", "Yoğunluk yüzünden ve bu yüzden müşterilerle birebir ilgilendi."},
		{"Tohum ektiği tarlada çalıştı", "Tarlada Ekim ve hasat işlerinde çalıştı."},
		{"Mart ayında sayım yaptı", "Counted the stock in March."},
	})
	apxFlagged(t, [][2]string{
		{"Satışları artırdı", "Satışları iki kat artırdı."},
		{"Sayım yaptı", "Counted the stock in March."},
		{"Sayım yaptı", "Ocak 2023'te sayım yaptı."},
		{"Sayım yaptı", "Opened a new ward in May 2019."},
		{"50 bin dolar bütçe hazırladı", "Prepared a budget of EUR 50,000."},
		{"Almanya'ya ihracat yaptı", "Prepared export documents for France."},
		{"Günde 10 000 paket sevk etti", "Shipped 100,000 parcels a day."},
		{"30 hastaya baktı", "Binlerce hastaya baktı."},
	})
	p := apxProfile("Hastalara baktı")
	for _, s := range []string{"I have six years of experience.", "9 ay staj yaptım.", "3. sınıf öğrencisiyim.", "6 yıl 2 ay çalıştım."} {
		if len(apxLetter(p, s)) == 0 {
			t.Errorf("%q not flagged", s)
		}
	}
}

func TestR44ApplyNoticeSentence(t *testing.T) {
	for _, c := range [][3]string{
		{"hemen", "en", "I can start immediately."}, {"2 hafta", "en", "My notice period is 2 weeks."}, {"1 ay", "en", "My notice period is 1 month."},
		{"2 weeks", "tr", "İhbar sürem: 2 hafta."}, {"8 hafta", "tr", "İhbar sürem: 8 hafta."}, {"Hemen", "tr", "Hemen başlayabilirim."},
		{"görüşmeden iki hafta sonra", "en", ""}, {"görüşmeden iki hafta sonra", "tr", "İhbar sürem: görüşmeden iki hafta sonra."}, {"4-6 weeks", "en", "My notice period is 4-6 weeks."},
	} {
		if got := noticeSentence(c[0], c[1]); got != c[2] {
			t.Errorf("%s in %s: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
