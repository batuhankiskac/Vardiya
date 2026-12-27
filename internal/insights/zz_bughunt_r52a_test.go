// file: internal/insights/zz_bughunt_r52a_test.go
package insights

import (
	"context"
	"strings"
	"testing"
)

// The number in the name of the skill is no invented result.
func TestR52FactHintWithANumberInAName(t *testing.T) {
	const good = "Bir servisi Kubernetes'e dağıttım."
	for _, c := range []struct {
		skill, hint string
		ok          bool
	}{
		{"Kubernetes", good, true},                              // control
		{"Kubernetes", "Dağıtım süresini %40 azalttım.", false}, // control
		{"ISO 9001", "Örnek bir işletme için ISO 9001 iç denetim planı hazırladım.", true},
		{"Office 365", "Office 365 ile ortak bir takvim kurdum.", true},
		{"4857 sayılı İş Kanunu", "4857 sayılı İş Kanunu'na göre örnek bir bordro hazırladım.", true},
	} {
		e := newEngine(t, &fakeRunner{answer: strings.Replace(planJSON, good, c.hint, 1)})
		p, err := e.GeneratePlan(context.Background(), c.skill, 7, nil, false)
		if shown := err == nil && p != nil && p.Project.FactHint == c.hint; shown != c.ok {
			t.Errorf("%s: hint %q shown = %v, want %v (err %v)", c.skill, c.hint, shown, c.ok, err)
		}
	}
}
