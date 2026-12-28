package quality

import "testing"

func r59aCheck(t *testing.T, rows map[string]bool) {
	t.Helper()
	for text, want := range rows {
		f, got := suspicious(Job{Company: "Acme", Title: "İlan", Description: text})
		if got != want {
			t.Errorf("%q: suspicious %v, want %v (%s)", text, got, want, f.Detail)
		}
	}
}

// A posting that asks for the fee and then warns of others is the classic lure.
func TestR59AFeeAskedBesideAWarning(t *testing.T) {
	r59aCheck(t, map[string]bool{
		// controls
		"If someone asks you for an application fee, it is a scam.":         false,
		"Bizim adımıza kayıt ücreti isteyen kişilere itibar etmeyiniz.":     false,
		"Eğitim ücreti saatlik 400 TL olarak eğitmene ödenir.":              false,
		"Kayıt ücreti 500 TL yatırın.":                                      true,
		"Kayıt ücreti 500 TL yatırın. Dolandırıcılara karşı dikkatli olun.": true,
		"Pay the registration fee of $50 by bank transfer.":                 true,
		"Pay the registration fee of $50 today, this is no scam.":           true,
		"Eğitim ücreti işe başlamadan önce ödenir.":                         true,
		// the same demand, the warning in the same sentence
		"Kayıt ücreti 500 TL yatırın, dolandırıcılara karşı dikkatli olun.":             true,
		"İşe başlamak için 500 TL kayıt ücreti yatırın, başka ilanlara itibar etmeyin.": true,
		"Pay the registration fee of $50 by bank transfer, other offers are scams.":     true,
		// the candidate pays the teacher
		"Eğitim ücreti işe başlamadan önce eğitmene ödenir.": true,
	})
}

// "kazanç" and "kazandıran" are what a lure for work at home says.
func TestR59ADailyMoneyFromHome(t *testing.T) {
	r59aCheck(t, map[string]bool{
		// controls
		"Garson: günlük 1.200 TL kazanç, SGK ilk günden.":                      false,
		"Motokuryelerimiz günlük 3.000 TL kazanıyor, sigorta ve yemek bizden.": false,
		"Evden çalışarak günlük 3.000 TL kazanın.":                             true,
		"Günlük 2.000 TL kazan, evden çalış!":                                  true,
		// the same offer as a noun
		"Evden günlük 2.000 TL kazanç, deneyim gerekmez.": true,
		"Telefonundan günlük 2.000 TL kazanç elde et!":    true,
		"Günlük 1.500 TL kazandıran ek iş, evden çalış!":  true,
	})
}
