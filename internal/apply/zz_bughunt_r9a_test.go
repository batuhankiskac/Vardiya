package apply

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestBughuntR9ABankAnswerNotUsed(t *testing.T) {
	for _, c := range []struct{ key, q string }{
		{QAvailability, "Ne zaman işe başlarsın?"},
		{QAvailability, "Ne zamandan itibaren çalışabilirsin?"},
		{QAvailability, "When could you join us?"},
		{QAvailability, "When can you start after graduation?"},
		{QAvailability, "Mezun olduktan sonra ne zaman başlayabilirsin?"},
		{QSalary, "Maddi beklentiniz nedir?"},
	} {
		p := profile.New()
		p.Answers = []profile.Answer{{ID: "ans.1", Question: c.q, Answer: "my answer"}}
		items, _ := baseAnswers(p, modelJob(), "tr", time.Now())
		if got := r8bAnswer(items, c.key); got.Text != "my answer" {
			t.Errorf("%s: the bank answer to %q is not used (text %q)", c.key, c.q, got.Text)
		}
	}
}

func TestBughuntR9ADrivingLicenceNotSeen(t *testing.T) {
	for _, l := range []profile.Licence{
		{ID: "lic.b", Name: "Araç kullanma belgesi", Class: "B"},
		{ID: "lic.b", Name: "Full UK licence", Class: "B"},
		{ID: "lic.b", Name: "Motosiklet", Class: "A2"},
	} {
		p := profile.New()
		p.Licences = []profile.Licence{l}
		if got, note := profileAnswerFor(p, QDrivingLicence, "tr"); got == "" {
			t.Errorf("%s (%s): no answer, note %q", l.Name, l.Class, note)
		}
	}
}
