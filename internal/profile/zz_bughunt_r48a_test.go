package profile

import (
	"encoding/json"
	"strings"
	"testing"
)

// Jobs kept from old to new; the CV adds two jobs and a school (the import lists
// schools first).
func TestBughuntR48ImportOrderWithASchool(t *testing.T) {
	p := &Profile{
		Experience: []Experience{{Company: "A", Start: "2006", End: "2008"}, {Company: "B", Start: "2009", End: "2011"}},
		Education:  []Education{{School: "Lise", Start: "2000", End: "2004"}},
	}
	Normalize(p)
	add := func(section string, v any) ImportChange {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return ImportChange{Section: section, Op: OpAdd, Payload: string(b)}
	}
	school := add("education", Education{School: "Master", Start: "2014", End: "2016"})
	c := add("experience", Experience{Company: "C", Start: "2012", End: "2014"})
	d := add("experience", Experience{Company: "D", Start: "2019"})
	for name, cs := range map[string][]ImportChange{"without a school": {d, c}, "with a school": {school, d, c}} {
		out, err := ApplyImport(p, cs)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range out.Experience {
			got = append(got, e.Company)
		}
		if s := strings.Join(got, " "); s != "A B C D" {
			t.Errorf("%s: %s, want A B C D", name, s)
		}
	}
}
