package profile

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestR47ImportIntoOldestFirstProfile(t *testing.T) {
	job := func(company, start, end string) Experience {
		return Experience{Company: company, Start: start, End: end}
	}
	apply := func(p *Profile, add ...Experience) *Profile {
		var cs []ImportChange
		for _, e := range add {
			b, _ := json.Marshal(e)
			cs = append(cs, ImportChange{Section: "experience", Op: OpAdd, Payload: string(b)})
		}
		out, err := ApplyImport(p, cs)
		if err != nil {
			t.Fatal(err)
		}
		Normalize(out)
		return out
	}
	names := func(p *Profile) string {
		var s []string
		for _, e := range p.Experience {
			s = append(s, e.Company)
		}
		return strings.Join(s, " ")
	}
	p := &Profile{}
	Normalize(p)
	// A CV that lists its jobs from old to new, then a newer copy of it.
	p = apply(p, job("A", "2010", "2012"), job("B", "2013", "2015"))
	if got := names(p); got != "A B" { // control
		t.Fatal(got)
	}
	if got := names(apply(p, job("C", "2016", "2018"))); got != "A B C" { // control
		t.Error(got)
	}
	if got := names(apply(p, job("C", "2016", "2018"), job("D", "2019", ""))); got != "A B C D" {
		t.Errorf("%s, want A B C D", got)
	}
}
