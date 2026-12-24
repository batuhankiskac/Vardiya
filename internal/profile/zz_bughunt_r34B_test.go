package profile

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// An imported job went below the older ones, and the CV prints the profile's order.
func TestBughuntR34BImportedJobInOrder(t *testing.T) {
	job := func(company, start, end string) Experience {
		return Experience{Company: company, Start: start, End: end}
	}
	for name, c := range map[string]struct {
		have, add []Experience
		want      string
	}{
		"newest":            {[]Experience{job("B", "2019-03", "2022-05"), job("A", "2015", "2019")}, []Experience{job("C", "2022-06", "")}, "C B A"},
		"two new":           {[]Experience{job("A", "2015", "2019")}, []Experience{job("C", "2022-06", ""), job("B", "2019", "2022")}, "C B A"},
		"older":             {[]Experience{job("C", "2022", "")}, []Experience{job("A", "2010", "2012")}, "C A"},
		"between":           {[]Experience{job("C", "2022", ""), job("A", "2010", "2012")}, []Experience{job("B", "2013", "2020")}, "C B A"},
		"no dates":          {[]Experience{job("B", "2022", "")}, []Experience{job("X", "", "")}, "B X"},
		"order of his own":  {[]Experience{job("A", "2010", "2012"), job("B", "2015", "2018")}, []Experience{job("C", "2020", "")}, "A B C"},
		"undated in list":   {[]Experience{job("A", "2010", "2012"), job("X", "", "")}, []Experience{job("C", "2020", "")}, "A X C"},
		"into an empty one": {nil, []Experience{job("A", "2010", "2012"), job("B", "2015", "")}, "A B"},
	} {
		p := &Profile{Experience: c.have}
		Normalize(p)
		var changes []ImportChange
		for _, e := range c.add {
			b, _ := json.Marshal(e)
			changes = append(changes, ImportChange{Section: "experience", Payload: string(b)})
		}
		out, err := ApplyImport(p, changes)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range out.Experience {
			got = append(got, e.Company)
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %s, want %s", name, s, c.want)
		}
		if len(p.Experience) != len(c.have) {
			t.Errorf("%s: the old profile was changed", name)
		}
	}
	p := &Profile{Education: []Education{{ID: "edu.a", School: "Lise", Start: "2010", End: "2014"}}}
	b, _ := json.Marshal(Education{School: "Üniversite", Start: "2014", End: "2018"})
	out, err := ApplyImport(p, []ImportChange{{Section: "education", Payload: string(b)}})
	if err != nil || out.Education[0].School != "Üniversite" {
		t.Errorf("education: %+v %v", out, err)
	}
}

// A CV rarely says "full time": a cook with 12 years, or a freelance translator,
// was a new graduate, lost the summary on the CV and saw junior jobs only.
func TestBughuntR34BStageOfUntypedWork(t *testing.T) {
	now := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	job := func(typ, start, end string) Experience {
		return Experience{Company: "Örnek", Type: typ, Start: start, End: end}
	}
	for name, c := range map[string]struct {
		exp  []Experience
		want string
	}{
		"cook, no type":        {[]Experience{job("", "2014", "2020"), job("", "2020-03", "")}, StageExperienced},
		"freelance translator": {[]Experience{job("freelance", "2016-01", "")}, StageExperienced},
		"five summers":         {[]Experience{job("seasonal", "2020-04", "2020-10"), job("seasonal", "2021-04", "2021-10"), job("seasonal", "2022-04", "2022-10"), job("seasonal", "2023-04", "2023-10")}, StageExperienced},
		"old internships":      {[]Experience{job("", "2024-07", "2024-09"), job("", "2025-06", "2025-12")}, StageNewGrad},
		"internships":          {[]Experience{job("internship", "2020", "2025")}, StageNewGrad},
		"volunteer":            {[]Experience{job("volunteer", "2015", "")}, StageNewGrad},
		"apprentice":           {[]Experience{job("apprenticeship", "2021", "2025")}, StageNewGrad},
		"no dates":             {[]Experience{job("", "", "")}, StageNewGrad},
		"none":                 {nil, StageNewGrad},
	} {
		p := &Profile{Experience: c.exp}
		if got := p.Stage(now); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
		p.Education = []Education{{School: "Ü", Start: "2025-09"}}
		if got := p.Stage(now); got != StageStudent {
			t.Errorf("%s, still studying: %s", name, got)
		}
	}
}
