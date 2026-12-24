package quality

import (
	"strings"
	"testing"
)

// Duties of office and shop work, and a perk of private schools, were read as
// money asked of the candidate.
func TestBughuntR39BHonestLines(t *testing.T) {
	for text, want := range map[string]bool{
		"Satın alma siparişlerinde ön ödeme koşullarını müzakere etmek.":                  false,
		"Araç kiralama sözleşmesi hazırlamak, depozito ve ön ödeme almak.":                false,
		"Üyelik kayıt bedeli ve aidat tahsil etmek.":                                      false,
		"Kredi dosya masrafı hakkında müşterileri bilgilendirmek.":                        false,
		"Ön ödeme, avans ve cari hesap mutabakatlarını yapmak.":                           false,
		"Personel çocukları için eğitim ücreti indirimi sağlanır.":                        false,
		"İstenen evraklar: ikametgah, sabıka kaydı, IBAN; maaş bu hesaba yatırılacaktır.": false,
		"Başlamak için kayıt ücreti yatırmak.":                                            true,
		"Şartlar: başlangıç için depozito vermek.":                                        true,
		"Kayıt ücreti ödeyerek hemen işe başlamak.":                                       true,
		"500 TL depozito ile işe başlamak.":                                               true,
		"Kayıt ücreti göndermek.":                                                         true,
		"Adayların başvuru ücreti ödemesi yapmak zorunda olduğunu bilmeniz gerekir.":      true,
		"Eğitim ücreti indirimli 1500 TL'dir.":                                            true,
		"Kayıt ücretini IBAN'a yatırınız.":                                                true,
		"Kart bedeli IBAN hesabımıza yatırılacaktır.":                                     true,
		"Depozito gerekir. Müşterileri bilgilendirmek.":                                   true,
		"Dosya masrafı adaydan alınır, işlemleri takip etmek.":                            true,
	} {
		if f, got := suspicious(Job{Company: "Acme", URL: "https://a.b", Description: text}); got != want {
			t.Errorf("flagged %v, want %v: %s (%s)", got, want, text, f.Detail)
		}
	}
}

// Openings of one employer share a text. "Senior Engineer" and "Engineer", or
// two shops of a chain, were "the same job on other sources"; "(m/w/d)" hid a
// true copy.
func TestBughuntR39BDuplicateTitles(t *testing.T) {
	long := strings.Repeat("We offer health insurance, a training budget and flexible hours to everybody in our team. ", 4)
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Kasiyer", "KASİYER", true}, {"Backend Engineer", "Backend Engineer (Remote)", true}, {"Muhasebe Uzmanı", "Muhasebe Uzmanı - İstanbul", true},
		{"Muhasebe Uzmanı", "İstanbul - Muhasebe Uzmanı", true}, {"Koch (m/w/d)", "Koch", true}, {"Koch (m/w/d)", "Koch (w/m/x)", true},
		{"Software Engineer, Backend", "Software Engineer, Backend | Acme", true}, {"Java Software Developer", "Software Developer Java", true},
		{"Satış Danışmanı - Kadıköy", "Satış Danışmanı - Şişli", false}, {"Senior Backend Engineer", "Junior Backend Engineer", false},
		{"Kıdemli Muhasebe Uzmanı", "Muhasebe Uzmanı", false}, {"Software Engineer II", "Software Engineer III", false},
		{"Yazılım Mühendisi", "Yazılım Mühendisi Stajyeri", false}, {"Store Manager", "Assistant Store Manager", false},
		{"Hemşire (Tam Zamanlı)", "Hemşire (Yarı Zamanlı)", false}, {"Almanca Bilen Müşteri Temsilcisi", "Rusça Bilen Müşteri Temsilcisi", false},
		{"Full Stack Software Engineer Payments", "Senior Full Stack Software Engineer Payments", false},
	} {
		for _, p := range [][2]string{{c.a, c.b}, {c.b, c.a}} {
			g := FindDuplicates([]Job{{ID: 1, Source: "lever", Company: "Acme GmbH", Title: p[0], City: "İstanbul", Description: long},
				{ID: 2, Source: "email:linkedin", Company: "Acme", Title: p[1], City: "İstanbul", Description: long}})
			if (len(g) > 0) != c.want {
				t.Errorf("%q and %q: duplicate %v, want %v", p[0], p[1], len(g) > 0, c.want)
			}
		}
	}
}
