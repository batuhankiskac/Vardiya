package apply

import "testing"

// Round 67, reviewer A: profile.AnswersOf.

// The answer names one of two tools; the other one is confirmed with it.
func TestR67AOneOfTwoThings(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"SAP ve Excel kullandınız mı?", "Evet", "SAP ve Excel kullandı.", false},                // control
		{"SAP ve Excel kullandınız mı?", "Kullandım", "SAP ve Excel kullandı.", false},           // control
		{"SAP kullandınız mı?", "SAP kullandım", "SAP kullandı.", false},                         // control
		{"50 hastayı takip ettiniz mi?", "Takip ettim", "50 hastayı takip etti.", false},         // control: R66A-7
		{"SAP ve Excel kullandınız mı?", "Excel'i kullandım", "SAP ile rapor hazırladı.", true},  // control
		{"SAP ve Excel kullandınız mı?", "Excel kullandım", "Excel ile rapor hazırladı.", false}, // control
		{"Did you use SAP and Excel?", "Yes, every day", "Used SAP for invoices.", false},        // control
		{"SAP ve Excel kullandınız mı?", "Excel kullandım", "SAP ile rapor hazırladı.", true},    // bug, new in R66
		{"SAP ve Excel kullandınız mı?", "Evet, sadece Excel", "SAP ile rapor hazırladı.", true}, // bug, older
		{"Did you use SAP and Excel?", "Yes, only Excel", "Used SAP for invoices.", true},        // bug, older
	})
}

// A capital letter before a figure is not always a name: "Migros'ta 12", "? About 12".
func TestR67AFigureAfterACapital(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Did you lead about 12 people?", "Yes, for 2 years", "Led 12 people.", true},                                     // control
		{"Did you use Office 365?", "Yes, with 20 users", "Used Office 365 with 20 users.", false},                        // control: R66A-6
		{"How big was the team? About 12 people?", "Yes", "Led a team of 12 people.", false},                              // control
		{"How big was the team? About 12 people?", "Yes, for 2 years", "Led a team of 12 people.", true},                  // bug
		{"How big was the team? About 12 people?", "Yes, almost 20", "Led a team of 12 people.", true},                    // bug
		{"Ekip kaç kişiydi? Yaklaşık 12 mi?", "Evet, 2 yıl boyunca", "12 kişilik ekibi yönetti.", true},                   // bug
		{"Şişli Migros'ta 12 kişilik bir ekibi yönettiniz mi?", "Evet, 2 yıl boyunca", "12 kişilik ekibi yönetti.", true}, // bug
		{"Did you see patients at Acme Hospital? Around 50 a day?", "Yes, for 2 years", "Saw 50 patients a day.", true},   // bug
	})
}
