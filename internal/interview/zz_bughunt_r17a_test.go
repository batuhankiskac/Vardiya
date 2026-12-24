package interview

import (
	"encoding/json"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/grounding"
)

// Regression of IV-5: names such as 3PL and 2FA count as claimed numbers, so one
// question to the interviewer rejects the whole preparation.
func TestBughuntR17ANameIsNoNumber(t *testing.T) {
	var r map[string]any
	if err := json.Unmarshal([]byte(reply(goodQ)), &r); err != nil {
		t.Fatal(err)
	}
	allowed := grounding.Numbers("Depo ve lojistik stajyeri", true)
	for _, ask := range []string{"Hangi 3PL firmalarıyla çalışıyorsunuz?", "Do you run regular 1on1 meetings?", "Do you use 2FA for the warehouse system?"} {
		r["ask"] = []string{ask}
		raw, _ := json.Marshal(r)
		if err := validator(map[string]string{"exp.atolye.b1": "Sayfalama ekledi."}, allowed)(raw); err != nil {
			t.Errorf("%q: whole prep rejected: %v", ask, err)
		}
	}
}

// Regression of AP-30: "On bin" without another Turkish letter supports nothing.
func TestBughuntR17AOnBinFact(t *testing.T) {
	if err := r16aCheck("On bin veri etiketledi.", "10.000 veri etiketledim."); err != nil {
		t.Error(err)
	}
}
