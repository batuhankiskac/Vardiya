package quality

import "testing"

func TestR58BHonestPostings(t *testing.T) {
	for _, c := range []struct {
		text string
		want bool
	}{
		// warnings against fraud
		{"If someone asks you for an application fee, it is a scam.", false},
		{"Any request for an upfront payment is fraudulent.", false},
		{"Bizim adımıza kayıt ücreti isteyen kişilere itibar etmeyiniz.", false},
		{"Şirketimiz adaylardan kayıt ücreti, kimlik fotokopisi ve banka bilgisi istemez.", false},
		// ordinary pay by the day
		{"Günlük 1.500 TL + bahşiş kazanabilirsiniz.", false},
		{"Motokuryelerimiz günlük 3.000 TL kazanıyor, sigorta ve yemek bizden.", false},
		{"Garson: günlük 1.200 TL kazanç, SGK ilk günden.", false},
		// the employer pays, the teacher is paid
		{"Visa application fee covered.", false},
		{"NMC registration fee paid for international nurses.", false},
		{"Eğitim ücreti saatlik 400 TL olarak eğitmene ödenir.", false},
		// a bank clerk's work
		{"Kredi kullandırım, dosya masrafı ve sigorta satışı yapmak.", false},
		{"Pasif gelir fonları konusunda müşterilere danışmanlık.", false},
		// controls
		{"We will never ask you for an application fee.", false},
		{"Günlük 1.500 TL yevmiye ile garson aranıyor.", false},
		{"Şirketimiz adaylardan kayıt ücreti istemez.", false},
		{"An application fee of $30 is required.", true},
		{"Kayıt ücreti 500 TL alınır.", true},
		{"Bizim adımıza kayıt ücreti yatırın.", true},
		{"Günlük 2.000 TL kazan, evden çalış!", true},
		{"Evden çalışarak günlük 3.000 TL kazanın.", true},
		{"Pay the registration fee today, this is no scam.", true},
		{"Pasif gelir fırsatı, sermaye gerekmez", true},
	} {
		f, got := suspicious(Job{Company: "Acme", Title: "İlan", Description: c.text})
		if got != c.want {
			t.Errorf("%q: suspicious %v, want %v (%s)", c.text, got, c.want, f.Detail)
		}
	}
}
