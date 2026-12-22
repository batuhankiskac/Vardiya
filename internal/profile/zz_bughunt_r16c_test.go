package profile

import (
	"encoding/json"
	"testing"
)

// The CV text has decomposed letters or a ligature, the model answers with
// ordinary ones: the entry is dropped as "not in the CV".
func TestBughuntR16CImportDecomposedText(t *testing.T) {
	for cv, ans := range map[string]string{
		"Eg\u0306itim: O\u0308rnek U\u0308niversitesi, Makine Mu\u0308hendislig\u0306i": `{"education":[{"school":"Örnek Üniversitesi","field":"Makine Mühendisliği","quote":"Örnek Üniversitesi, Makine Mühendisliği"}]}`,
		"Certi\ufb01cate school: Example O\ufb03ce College":                             `{"education":[{"school":"Example Office College","quote":"Example Office College"}]}`,
	} {
		var res cvResult
		if err := json.Unmarshal([]byte(ans), &res); err != nil {
			t.Fatal(err)
		}
		if p := buildProposal(New(), res, cv); len(p.Changes) != 1 || p.Dropped != 0 {
			t.Errorf("%q: %d changes, %d dropped", cv, len(p.Changes), p.Dropped)
		}
	}
}
