package profile

import (
	"encoding/json"
	"testing"
)

// A licence whose dates the model read the wrong way round blocks saving the
// whole CV import; experience, education and projects drop such an end.
func TestBughuntR12BLicenceDatesDoNotBlockImport(t *testing.T) {
	var res cvResult
	if err := json.Unmarshal([]byte(`{"licences":[{"name":"Surucu belgesi","class":"B","date":"2026-05","expires":"2021-05","quote":"Surucu belgesi B sinifi"}]}`), &res); err != nil {
		t.Fatal(err)
	}
	prop := buildProposal(New(), res, "Ayse Yilmaz, Surucu belgesi B sinifi 05/2021 - 05/2026")
	p, err := ApplyImport(New(), prop.Changes)
	if err != nil || len(p.Licences) != 1 {
		t.Fatal(err, len(p.Licences))
	}
	for _, i := range Validate(p) {
		if i.Severity == SevError {
			t.Errorf("the import cannot be saved: %s %s", i.Path, i.Message)
		}
	}
}
