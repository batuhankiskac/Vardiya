package interview

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/grounding"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// "Over 10 years" from somebody with 10.5 years rejected the whole preparation.
func TestBughuntR38CYearsInOutline(t *testing.T) {
	p := profile.New()
	p.Experience = []profile.Experience{{Company: "Globex", Role: "Cook", Type: "full_time", Start: "2016-07", Bullets: []profile.Bullet{{Text: "Cooked"}}}}
	profile.Normalize(p)
	id := p.Experience[0].Bullets[0].ID
	stated := grounding.StatedBy(p, time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))
	for text, ok := range map[string]bool{"Say that you have cooked for over 10 years": true, "I have 10.5 years of experience": true, "Cooked for 10 guests": false, "Cooked for 14 years": false} {
		var qs []map[string]any
		for i := 0; i < minQuestions; i++ {
			qs = append(qs, map[string]any{"kind": "technical", "text": fmt.Sprint("Question ", i), "fact_ids": []string{id}, "star": map[string]string{"action": text}})
		}
		raw, _ := json.Marshal(map[string]any{"questions": qs, "ask": []string{}})
		if err := validator(factIndex(p), nil, stated)(raw); (err == nil) != ok {
			t.Errorf("%s: %v", text, err)
		}
	}
}
