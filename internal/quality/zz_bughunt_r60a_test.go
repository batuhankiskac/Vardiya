// file: internal/quality/zz_bughunt_r60a_test.go
package quality

import "testing"

func r60aCheck(t *testing.T, rows map[string]bool) {
	t.Helper()
	for text, want := range rows {
		t.Run(text, func(t *testing.T) {
			f, got := suspicious(Job{Company: "Acme", Title: "İlan", Description: text})
			if got != want {
				t.Errorf("suspicious %v, want %v (%s)", got, want, f.Detail)
			}
		})
	}
}

// A warning that quotes the demand, or lists what swindlers ask for, is a warning.
func TestR60AFraudWarningThatQuotesTheDemand(t *testing.T) {
	r60aCheck(t, map[string]bool{
		// controls
		"Bizim adımıza kayıt ücreti isteyen kişilere itibar etmeyiniz.":                 false,
		"If someone asks you for an application fee, it is a scam.":                     false,
		"Kayıt ücreti 500 TL yatırın, dolandırıcılara karşı dikkatli olun.":             true,
		"Pay the registration fee of $50 by bank transfer, other offers are scams.":     true,
		"İşe başlamak için 500 TL kayıt ücreti yatırın, başka ilanlara itibar etmeyin.": true,
		// warnings
		"Sizden \"kayıt ücreti yatırın\" diyen kişilere itibar etmeyiniz.":                                false,
		"Kayıt ücreti yatırın diyen dolandırıcılara itibar etmeyin.":                                      false,
		"Beware: anyone who asks you to send money, pay a registration fee or buy equipment is a scam.":   false,
		"If someone tells you to transfer money, pay a training fee or share bank details, it is a scam.": false,
	})
}

// "telefon" is also what is sold, repaired, or needed by a courier.
func TestR60ADailyMoneyBesideATelephone(t *testing.T) {
	r60aCheck(t, map[string]bool{
		// controls
		"Garson: günlük 1.200 TL kazanç, SGK ilk günden.": false,
		"Telefonundan günlük 2.000 TL kazanç elde et!":    true,
		"Evden günlük 2.000 TL kazanç, deneyim gerekmez.": true,
		// ordinary jobs
		"Telefon satış danışmanı, günlük 1.500 TL kazanç, SGK ilk günden.":             false,
		"Telefon tamir ustası günlük 2.000 TL kazanç.":                                 false,
		"Motokurye: günlük 3.000 TL kazanç, akıllı telefonunuz ve ehliyetiniz olmalı.": false,
	})
}
