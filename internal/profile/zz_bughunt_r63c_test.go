package profile

import "testing"

// R63B-1/2: what the evidence of a bullet says in the user's own words.
func TestR63AnswersOf(t *testing.T) {
	for in, want := range map[string]string{
		EvidenceText([]QA{{"20 or 50 patients?", "I do not remember"}}):      "I do not remember",
		EvidenceText([]QA{{"Docker kullandın mı?", "Evet, her gün"}}):        "Docker kullandın mı? Evet, her gün",
		EvidenceText([]QA{{"Docker veya Kubernetes kullandın mı?", "Evet"}}): "Evet",
		EvidenceText([]QA{{"A → B | C?", "12 | 13"}, {"Tools?", "Excel"}}):   "12, 13 | Excel",
		"günde 40 masa": "günde 40 masa", // written by hand
	} {
		if got := AnswersOf(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	for said, want := range map[string]bool{"raporları excelde tuttum": true, "excellent work": false, "excel": true} {
		if namesTool(said, "Excel") != want {
			t.Errorf("Excel in %q, want %v", said, want)
		}
	}
	p := &Profile{Experience: []Experience{{ID: "e", Company: "A", Role: "B", Bullets: []Bullet{{ID: "e.b1", Text: "new text"}}}}}
	if _, err := AddStrengthened(p, []Strengthened{{BulletID: "e.b1", Old: "old text", Text: "better"}}); err == nil {
		t.Error("a proposal for a text the user has rewritten was added")
	}
}
