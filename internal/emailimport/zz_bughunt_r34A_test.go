package emailimport

import "testing"

// From round 33 (EM-124): "fully staffed" was only known at the end of the sentence.
func TestBughuntR34AFullyStaffed(t *testing.T) {
	for _, c := range [][2]string{
		{"rejected", "Maalesef kadromuz şu an tam, ilginiz için teşekkürler."},
		{"rejected", "Maalesef kadromuz şu anda tam dolu, başvurunuz için teşekkürler."},
		{"rejected", "Maalesef kadromuz şu an için tam, başvurunuz için teşekkür ederiz."},
		{"interview", "Merhaba, maalesef kadromuz için tam aradığımız profili bulmakta zorlanıyorduk, sizi görüşmeye davet etmek isteriz."},
		{"none", "Maalesef bu hafta yoğunuz ama kadromuz için tam size göre bir pozisyon var, yarın 14:00'te görüşmeye bekliyoruz."},
		{"interview", "Maalesef kadromuz şu an tam zamanlı değil, sizi görüşmeye davet etmek isteriz."},
	} {
		if got := r31Kind("Başvurunuz", c[1]); got != c[0] {
			t.Errorf("got %s, want %s: %s", got, c[0], c[1])
		}
	}
}

// From round 33 (EM-123): a sentence of the board above the first posting
// became its title, and the title the employer.
func TestBughuntR34ASentenceAbovePosting(t *testing.T) {
	for first, title := range map[string]string{
		"Aramanıza uygun yeni ilanlar var!\nNurse": "Nurse", "Bugün 5 yeni ilan bulundu.\nNurse": "Nurse",
		"İlanlar güncellendi.\nNurse": "Nurse", "We found 3 new matches.\nNurse": "Nurse", "Dear Sam.\nNurse": "Nurse", "Günaydın Ayşe!\nNurse": "Nurse",
		"Satış Müdür Yrd.": "Satış Müdür Yrd.", "Nurses needed!": "Nurses needed!", "Barista - multiple openings!": "Barista - multiple openings!",
		"Acil garson aranıyor!": "Acil garson aranıyor!", "İlan Reklam Uzm.": "İlan Reklam Uzm.",
	} {
		ms, err := ParseInput([]byte(first + "\nAcme\nAnkara\nThis company is actively hiring\nView job: " + r31cLI))
		if err != nil {
			t.Fatal(err)
		}
		if got := Extract(ms); len(got) != 1 || got[0].Title != title || got[0].Company != "Acme" || got[0].Location != "Ankara" {
			t.Errorf("%q: %+v", first, got)
		}
	}
}
