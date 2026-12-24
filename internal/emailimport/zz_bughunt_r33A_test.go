package emailimport

import "testing"

// From round 32: a title that ends with a full stop, "!" or "?" was dropped as
// a greeting, so the employer became the title.
func TestBughuntR33ATitleWithStop(t *testing.T) {
	for first, title := range map[string]string{
		"Satış Müdür Yrd.": "Satış Müdür Yrd.", "Muhasebe Uzm.": "Muhasebe Uzm.", "Nurses needed!": "Nurses needed!",
		"Looking for a barista?": "Looking for a barista?", "Customer Support Representative with...": "Customer Support Representative with...",
		"Hi Sam,\nNurse": "Nurse", "Merhaba!\nNurse": "Nurse", "New jobs for you!\nNurse": "Nurse", "Size uygun ilanlar bulduk.\nNurse": "Nurse", "New jobs:\nNurse": "Nurse",
	} {
		ms, err := ParseInput([]byte(first + "\nAcme\nAnkara\nThis company is actively hiring\nView job: " + r31cLI))
		if err != nil {
			t.Fatal(err)
		}
		got := Extract(ms)
		if len(got) != 1 || got[0].Title != title || got[0].Company != "Acme" || got[0].Location != "Ankara" {
			t.Errorf("%q: %+v", first, got)
		}
	}
}

// From round 32: "tam" ("exactly") anywhere behind "kadromuz" was "fully
// staffed", and some forms of "uygun bulmamak" got lost.
func TestBughuntR33AUnfortunately(t *testing.T) {
	for _, c := range [][2]string{
		{"interview", "Merhaba, maalesef kadromuz için tam aradığımız profili bulmakta zorlanıyorduk, sizi görüşmeye davet etmek isteriz."},
		{"none", "Maalesef bu hafta yoğunuz ama kadromuz için tam size göre bir pozisyon var, yarın 14:00'te görüşmeye bekliyoruz."},
		{"rejected", "Maalesef kadromuz tam, ilginiz için teşekkürler."},
		{"rejected", "Maalesef kadromuz şu an tam olduğu için başvurunuzu ilerletemiyoruz."},
		{"rejected", "Maalesef kadrolarımız tam."},
		{"rejected", "Maalesef deneyiminizi yeterli bulmamaktayız."},
		{"rejected", "Maalesef yönetimimiz sizi uygun bulmamaktadır."},
	} {
		if got := r31Kind("Başvurunuz", c[1]); got != c[0] {
			t.Errorf("got %s, want %s: %s", got, c[0], c[1])
		}
	}
}
