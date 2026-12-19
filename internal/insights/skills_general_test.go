package insights

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestGeneralSkillGroups(t *testing.T) {
	n := NewNormalizer()
	for _, pair := range [][2]string{
		{"OHS", "İş Sağlığı ve Güvenliği"}, {"Patient care", "Hasta bakımı"}, {"Logo Tiger", "Logo"},
		{"Class B Driving Licence", "B sınıfı ehliyet"}, {"MS Excel", "Excel"}, {"Payroll", "Bordro"},
	} {
		if a, b := n.Key(pair[0]), n.Key(pair[1]); a != b {
			t.Errorf("%q (%s) and %q (%s) must share a key", pair[0], a, pair[1], b)
		}
	}
	p := profile.New()
	p.Licences = []profile.Licence{{ID: "lic.surucu", Name: "Sürücü belgesi", Class: "B"}}
	got := ProfileSkills(p, n)
	if ids := got[n.Key("B sınıfı ehliyet")]; len(ids) != 1 || ids[0] != "lic.surucu" {
		t.Errorf("driving licence must prove 'B sınıfı ehliyet': %v", got)
	}
}
