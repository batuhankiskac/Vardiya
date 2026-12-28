package apply

import "testing"

// Round 66, reviewer A: profile.AnswersOf.

// The user corrects a length of time; the one of the question stays supported.
func TestR66ACorrectedDuration(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Did you cut onboarding to 2 weeks?", "Yes, 3 weeks", "Cut onboarding to 2 weeks.", true},                 // control
		{"Did you cut onboarding to 2 weeks?", "Yes", "Cut onboarding to 2 weeks.", false},                         // control
		{"Günde 50 hastaya baktınız mı?", "Evet, 2 yıl boyunca", "Günde 50 hastaya baktı.", true},                  // since R66: any figure of the answer
		{"Did you see 50 patients a day?", "Yes, for 2 years", "Saw 50 patients a day.", true},                     // since R66: any figure of the answer
		{"Raporlama süresini 2 saate indirdiniz mi?", "Evet", "Raporlama süresini 2 saate indirdi.", false},        // control
		{"Raporlama süresini 2 saate indirdiniz mi?", "Evet, 3 saat", "Raporlama süresini 2 saate indirdi.", true}, // bug
		{"Eğitimi 2 haftaya indirdiniz mi?", "Evet, 3 hafta", "Eğitimi 2 haftaya indirdi.", true},                  // bug
		{"Did you cut onboarding to 2 weeks?", "Yes, 10 days", "Cut onboarding to 2 weeks.", true},                 // bug
		{"Did you complete a 200-hour training?", "Yes, 120 hours", "Completed a 200-hour training.", true},        // bug
	})
}

// A quantity taken for a year.
func TestR66AQuantityIsNoYear(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Ayda 5000 müşteriye ulaştınız mı?", "Evet, 3000'den fazla", "Ayda 5000 müşteriye ulaştı.", true}, // control
		{"Ayda 5000 müşteriye ulaştınız mı?", "Evet, 2000 kadar", "Ayda 5000 müşteriye ulaştı.", true},     // control
		{"Ayda 5000 müşteriye ulaştınız mı?", "Evet, 2020'den beri", "Ayda 5000 müşteriye ulaştı.", true},  // since R66: any figure of the answer
		{"Ayda 5000 müşteriye ulaştınız mı?", "Evet, 2000'den fazla", "Ayda 5000 müşteriye ulaştı.", true}, // bug
	})
}

// Ordinary ways to say when.
func TestR66AYearsInOtherWords(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Did you see 50 patients a day?", "Yes, in 2022", "Saw 50 patients a day.", true},                 // since R66: any figure of the answer
		{"Günde 50 hastaya baktınız mı?", "Evet, 2021 yılında", "Günde 50 hastaya baktı.", true},           // since R66: any figure of the answer
		{"Did you see 50 patients a day?", "Yes, about 20", "Saw 50 patients a day.", true},                // control
		{"Did you see 50 patients a day?", "Yes, from 2019 to 2021", "Saw 50 patients a day.", true},       // since R66: any figure of the answer
		{"Did you see 50 patients a day?", "Yes, 2019-2021", "Saw 50 patients a day.", true},               // since R66: any figure of the answer
		{"Did you see 50 patients a day?", "Yes, in March 2022", "Saw 50 patients a day.", true},           // since R66: any figure of the answer
		{"Did you see 50 patients a day?", "Yes, until 2022", "Saw 50 patients a day.", true},              // since R66: any figure of the answer
		{"Günde 50 hastaya baktınız mı?", "Evet, 2019-2021 arası", "Günde 50 hastaya baktı.", true},        // since R66: any figure of the answer
		{"Günde 50 hastaya baktınız mı?", "Evet, 2022 yazında", "Günde 50 hastaya baktı.", true},           // since R66: any figure of the answer
		{"Did you see 50 patients a day?", "Yes, in a 6-month internship", "Saw 50 patients a day.", true}, // since R66: any figure of the answer
	})
}

// Another figure, in words.
func TestR66ACorrectedInWords(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Did you see 50 patients a day?", "Yes, about 20", "Saw 50 patients a day.", true},         // control
		{"Did you see 50 patients a day?", "Yes, a bit less", "Saw 50 patients a day.", true},       // control
		{"Did you see 50 patients a day?", "Yes, for two years", "Saw 50 patients a day.", true},    // since R66: any figure of the answer
		{"Günde 50 hastaya baktınız mı?", "Evet, iki yıl boyunca", "Günde 50 hastaya baktı.", true}, // since R66: any figure of the answer
		{"Günde 50 hastaya baktınız mı?", "Evet ama daha az", "Günde 50 hastaya baktı.", true},      // control
		{"Did you see 50 patients a day?", "Yes, about twenty", "Saw 50 patients a day.", true},     // bug
		{"Günde 50 hastaya baktınız mı?", "Evet, yirmi kadar", "Günde 50 hastaya baktı.", true},     // bug
		{"Günde 50 hastaya baktınız mı?", "Evet, daha az", "Günde 50 hastaya baktı.", true},         // bug
		{"Did you see 50 patients a day?", "Yes, half of that", "Saw 50 patients a day.", true},     // bug
	})
}

// Digits that belong to a name go with the figures.
func TestR66ADigitsOfAName(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Did you manage B2B sales?", "Yes", "Managed B2B sales.", false},                                // control
		{"Did you work with ISO 9001?", "Yes, in 2 plants", "Worked with ISO 9001 in 2 plants.", false},  // control
		{"Did you see 50 patients a day?", "Yes, 20 patients", "Saw 50 patients a day.", true},           // control
		{"Did you manage B2B sales?", "Yes, 20 customers", "Managed B2B sales for 20 customers.", false}, // bug
		{"B2B satış yaptınız mı?", "Evet, 20 müşteriye", "20 müşteriye B2B satış yaptı.", false},         // bug
		{"Did you use Office 365?", "Yes, with 20 users", "Used Office 365 with 20 users.", false},       // bug
	})
}

// A comma that separates no choices.
func TestR66ACommaIsNoChoice(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Did you serve 1000 customers?", "Yes", "Served 1000 customers.", false},                    // control
		{"Did you use Excel, SAP or Netsis?", "Yes", "Used SAP for invoices.", true},                 // control
		{"Did you use Excel, SAP?", "Yes", "Used SAP for invoices.", true},                           // control
		{"Did you serve 1,000 customers?", "Yes", "Served 1,000 customers.", false},                  // bug
		{"Did you handle a budget of USD 40,000?", "Yes", "Handled a budget of USD 40,000.", false},  // bug
		{"In your last job, did you see 50 patients a day?", "Yes", "Saw 50 patients a day.", false}, // bug
	})
}

// A plain yes that is not read.
func TestR66AYesNotRead(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Did you see 50 patients a day?", "I did, every day", "Saw 50 patients a day.", false},       // control
		{"Did you see 50 patients a day?", "Yes, no problem", "Saw 50 patients a day.", false},        // control
		{"Günde 50 hastaya baktınız mı?", "Tabii ki", "Günde 50 hastaya baktı.", false},               // control
		{"Günde 50 hastaya baktınız mı?", "Baktım", "Günde 50 hastaya baktı.", false},                 // control
		{"Did you use SAP?", "I did it by hand", "Used SAP for invoices.", true},                      // control
		{"Günde 50 hastaya baktınız mı?", "Tabii ki hayır", "Günde 50 hastaya baktı.", true},          // control
		{"Günde 50 hastaya baktınız mı?", "Unuttum", "Günde 50 hastaya baktı.", true},                 // control
		{"Did you see 50 patients a day?", "I did every day", "Saw 50 patients a day.", false},        // bug
		{"Did you see 50 patients a day?", "Of course", "Saw 50 patients a day.", false},              // bug
		{"Günde 50 hastaya baktınız mı?", "Tabiki", "Günde 50 hastaya baktı.", false},                 // bug
		{"50 hastayı takip ettiniz mi?", "Takip ettim", "50 hastayı takip etti.", false},              // bug
		{"Did you see 50 patients a day?", "Yes, with no help", "Saw 50 patients a day.", false},      // bug
		{"Did you train 20 new staff?", "Yes, in less than a month", "Trained 20 new staff.", true},   // since R66: any figure of the answer
		{"Günde 50 hastaya baktınız mı?", "Evet, hiç ara vermeden", "Günde 50 hastaya baktı.", false}, // bug
	})
}

// A count of something else. Low value: a safe rule is narrow.
func TestR66AOtherCount(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Did you see 50 patients a day?", "Yes, about 20", "Saw 50 patients a day.", true},          // control
		{"Did you see 50 patients a day?", "Yes, 20 people a day", "Saw 50 patients a day.", true},   // control
		{"Did you see 50 patients a day?", "Yes, with 2 colleagues", "Saw 50 patients a day.", true}, // since R66: any figure of the answer
		{"Günde 50 hastaya baktınız mı?", "Evet, 2 hemşireyle", "Günde 50 hastaya baktı.", true},     // since R66: any figure of the answer
	})
}

// "Europe" is no currency.
func TestR66AEuropeIsNoCurrency(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"How many USD did you sell a month?", "50,000 in two regions", "Sold USD 50,000 a month.", false}, // control
		{"How many USD did you sell a month?", "50,000 euros", "Sold USD 50,000 a month.", true},           // control
		{"How many USD did you sell a month?", "50,000 across Europe", "Sold USD 50,000 a month.", false},  // bug
	})
}
