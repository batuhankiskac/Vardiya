package interview

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/grounding"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestR44OutlineStatesLengthAndClassYear(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	p := &profile.Profile{
		Education:  []profile.Education{{School: "Ankara Üniversitesi", Field: "Hemşirelik", ClassYear: 4}},
		Experience: []profile.Experience{{Company: "Acıbadem", Role: "Stajyer", Type: "internship", Start: "2024-10", End: "2025-03"}},
	}
	profile.Normalize(p)
	for _, s := range []string{"Acıbadem'de 6 ay staj yaptın.", "4. sınıf öğrencisisin."} {
		q := fmt.Sprintf(`{"kind":"behavioral","text":"Soru?","why":"","skill":"","fact_ids":[%q,%q],"star":{"situation":%q,"task":"","action":"Anlat.","result":""},"prepare":""}`,
			p.Experience[0].ID, p.Education[0].ID, s)
		raw := json.RawMessage(`{"questions":[` + strings.Repeat(q+",", 4) + q + `],"ask":[]}`)
		if err := validator(factIndex(p), nil, grounding.StatedBy(p, now))(raw); err != nil {
			t.Errorf("%q: the whole preparation is refused: %v", s, err)
		}
	}
	if !strings.Contains(profile.PromptText(p, now), "class year 4") {
		t.Error("the prompt states the class year")
	}
}
