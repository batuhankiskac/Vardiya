package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// "ß" is folded to two letters: every capital behind it was looked for one place too far.
func TestR95ASkillBehindASharpS(t *testing.T) {
	for _, c := range []struct {
		skill, text string
		want        bool
	}{
		// Controls: right today.
		{"Excel", "Wir sitzen in der Hauptstrasse 5. Kenntnisse: Excel", true},
		{"SAP", "Wir sitzen in der Hauptstraße 5. Kenntnisse: SAP", true},
		{"Go", "Wir sitzen in der Hauptstrasse 5. Sie arbeiten mit Go im Team.", true},
		{"Go", "Unser Büro ist in der Hauptstraße 5. You go to work by bike.", false},
		{"Word", "Hauptstrasse 5. We spread the word about health.", false},

		{"Excel", "Wir sitzen in der Hauptstraße 5. Kenntnisse: Excel", true},
		{"Word", "Außendienst in Kassel. Sichere Kenntnisse in Word erwünscht.", true},
		{"Go", "Wir sitzen in der Hauptstraße 5. Sie arbeiten mit Go im Team.", true},
		{"Outlook", "Spaß am Kontakt mit Kunden. Kenntnisse: Outlook", true},
	} {
		s, ok := newLocalSkill(c.skill)
		if got := newSkillText(c.text, "de").mentions(s); !ok || got != c.want {
			t.Errorf("%s in %q: %v, want %v", c.skill, c.text, got, c.want)
		}
	}
}

// The hours or the contract beside "Remote" are no town: who does not want remote work is
// not shown "Germany / Remote / Full-time".
func TestR95AContractWordsAreNoTown(t *testing.T) {
	for _, c := range []struct {
		loc  string
		fail bool
	}{
		// Controls: right today.
		{"Germany / Remote", true},
		{"Germany / Fully Remote", true},
		{"Remote / Full Time", true},
		{"Berlin | Remote | Full-time", false},
		{"Kassel, Germany / Remote", false},
		{"Kassel / Remote", false},
		{"Bavaria / Remote", false},
		{"Germany (Remote or Hybrid)", false},

		{"Remote | Full-time", true},
		{"Germany / Remote / Full-time", true},
		{"Remote | Germany | Full-time", true},
		{"100% Remote / Germany", true},
		{"Germany / Remote (100%)", true},
		{"Remote / Vollzeit", true},
		{"Remote / Permanent", true},
		{"Remote / Work from home", true},
		{"Uzaktan / Evden Çalışma", true},
		{"Remote / EST", true},
	} {
		p := &profile.Profile{}
		p.Basics.Country = "DE"
		p.Preferences.Cities = []string{"Germany"} // RemoteOK is off
		j := collect.Normalize(model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSLever},
			sources.RawJob{SourceID: "1", URL: "https://acme.example/1", Title: "Accountant", LocationText: c.loc})
		if v, d := checkLocation(p, j); (v == fail) != c.fail {
			t.Errorf("posting in %q (%s): %v %q, want excluded %v", c.loc, j.Remote, v, d, c.fail)
		}
	}
}
