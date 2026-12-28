package apply

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

func r64aFlagged(t *testing.T, rows []struct {
	q, a, text string
	flagged    bool
}) {
	t.Helper()
	p := &profile.Profile{Experience: []profile.Experience{{ID: "exp.a", Role: "Hemşire", Company: "Acme", Bullets: []profile.Bullet{{ID: "exp.a.b1", Text: "Hasta bakımı yaptı"}}}}}
	for _, c := range rows {
		fl := CheckFromAnswers(p, "exp.a.b1", c.text, profile.EvidenceText([]profile.QA{{Question: c.q, Answer: c.a}}))
		if hasErrors(fl) != c.flagged {
			t.Errorf("%q answered %q: %q flagged = %v, want %v %+v", c.q, c.a, c.text, !c.flagged, c.flagged, fl)
		}
	}
}

// An answer that begins like a yes and then takes the figure of the question back.
func TestR64AAYesThatIsNone(t *testing.T) {
	r64aFlagged(t, []struct {
		q, a, text string
		flagged    bool
	}{
		{"Günde 50 hastaya baktınız mı?", "Evet", "Günde 50 hastaya baktı.", false},                      // control
		{"Docker kullandın mı?", "Evet, her gün", "Docker kullandı.", false},                             // control
		{"Günde 50 hastaya baktınız mı?", "Hayır", "Günde 50 hastaya baktı.", true},                      // control
		{"Did you see 50 patients a day?", "Yes, about 20", "Saw 20 patients a day.", false},             // control
		{"Günde 50 hastaya baktınız mı?", "Tabii ki hayır", "Günde 50 hastaya baktı.", true},             // bug
		{"Günde 50 hastaya baktınız mı?", "Evet ama 50 değil, daha az", "Günde 50 hastaya baktı.", true}, // bug
		{"Did you see 50 patients a day?", "Yes, about 20", "Saw 50 patients a day.", true},              // bug
		{"Did you see 50 patients a day?", "Yes, but I do not remember how many", "Saw 50 patients a day.", true},
	})
}

// What the user confirmed in other words, and the unit the question asked for.
func TestR64AHonestAnswersAreNotInvented(t *testing.T) {
	r64aFlagged(t, []struct {
		q, a, text string
		flagged    bool
	}{
		{"Excel kullandınız mı?", "Evet", "Excel ile rapor hazırladı.", false},                                  // control
		{"Aylık ciro ne kadardı?", "150.000 TL", "Aylık 150.000 TL ciro yaptı.", false},                         // control
		{"Excel veya SAP kullandınız mı?", "Hatırlamıyorum", "SAP kullandı.", true},                             // control: R63B-1
		{"Excel kullandınız mı?", "Hayır", "Excel ile rapor hazırladı.", true},                                  // control: R63B-1
		{"Excel kullandınız mı?", "Kullandım", "Excel ile rapor hazırladı.", false},                             // bug
		{"Did you use Excel?", "I did, every day", "Used Excel for reports every day.", false},                  // bug
		{"Aylık cironuz kaç TL idi?", "150.000", "Aylık 150.000 TL ciro yaptı.", false},                         // bug
		{"What was the monthly budget in USD?", "40,000", "Worked with a monthly budget of USD 40,000.", false}, // bug
	})
}
