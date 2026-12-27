// file: internal/interview/zz_bughunt_r49b_test.go
package interview

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/grounding"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// A teacher whose profile says "sekizinci sınıf" got no preparation at all when
// an outline said "8. sınıf".
func TestR49OrdinalWordsAreNumbers(t *testing.T) {
	for _, c := range []struct {
		fact, outline string
		ok            bool
	}{
		{"Sekizinci sınıf öğrencilerini LGS'ye hazırladım", "8. sınıfları LGS'ye nasıl hazırladığını anlat", true},
		{"Taught third grade reading", "Describe your 3rd grade reading lessons", true},
		// controls
		{"8. sınıf öğrencilerini LGS'ye hazırladım", "8. sınıfları LGS'ye nasıl hazırladığını anlat", true},
		{"Üç vardiyada çalıştım", "3 vardiyada çalıştığını anlat", true},
		{"Sekizinci sınıf öğrencilerini LGS'ye hazırladım", "7. sınıfları nasıl hazırladığını anlat", false},
	} {
		p := profile.New()
		p.Experience = []profile.Experience{{Company: "Atatürk Ortaokulu", Role: "Öğretmen", Start: "2020-09", End: "2022-06", Bullets: []profile.Bullet{{Text: c.fact}}}}
		profile.Normalize(p)
		var qs []map[string]any
		for i := 0; i < minQuestions; i++ {
			qs = append(qs, map[string]any{"kind": "technical", "text": fmt.Sprint("Question ", i), "fact_ids": []string{p.Experience[0].Bullets[0].ID}, "star": map[string]string{"action": c.outline}})
		}
		raw, _ := json.Marshal(map[string]any{"questions": qs, "ask": []string{}})
		stated := grounding.StatedBy(p, time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC))
		if err := validator(factIndex(p), nil, stated)(raw); (err == nil) != c.ok {
			t.Errorf("fact %q, outline %q: accepted %v, want %v (%v)", c.fact, c.outline, err == nil, c.ok, err)
		}
	}
}
