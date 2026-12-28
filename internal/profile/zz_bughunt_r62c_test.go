package profile

import (
	"encoding/json"
	"testing"
)

// R62B-1: a review that stayed open while the profile changed.
func TestR62StillFits(t *testing.T) {
	js := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	p := &Profile{Experience: []Experience{{ID: "e1", Company: "Acme", Role: "Hemşire", Start: "2020-05", End: "2022-01"}}}
	add := func(company string) ImportChange {
		return ImportChange{Section: "experience", Op: OpAdd, Payload: js(Experience{Company: company, Role: "Hemşire", Start: "2020"})}
	}
	twice := add("Acme")
	twice.Duplicate = true
	for name, c := range map[string]struct {
		change ImportChange
		fits   bool
	}{
		"control: new job":            {add("Globex"), true},
		"job added meanwhile":         {add("Acme"), false},
		"duplicate ticked on purpose": {twice, true},
		"end filled meanwhile":        {ImportChange{Section: "experience", Op: OpFill, Payload: js(itemEnd{ItemID: "e1", End: "2023"})}, false},
		"end of a deleted job":        {ImportChange{Section: "experience", Op: OpFill, Payload: js(itemEnd{ItemID: "gone", End: "2023"})}, false},
		"bullet of a deleted job":     {ImportChange{Section: "bullet", Op: OpAdd, Payload: js(map[string]any{"section": "experience", "itemId": "gone", "bullet": Bullet{Text: "x"}})}, false},
		"control: bullet":             {ImportChange{Section: "bullet", Op: OpAdd, Payload: js(map[string]any{"section": "experience", "itemId": "e1", "bullet": Bullet{Text: "x"}})}, true},
	} {
		got := StillFits(p, []ImportChange{c.change})
		if (len(got) == 1) != c.fits {
			t.Errorf("%s: kept=%v, want %v", name, len(got) == 1, c.fits)
		}
		if _, err := ApplyImport(p, got); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
