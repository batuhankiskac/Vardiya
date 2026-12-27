package profile

import (
	"encoding/json"
	"strings"
	"testing"
)

func newChange(section string, v any) ImportChange {
	b, _ := json.Marshal(v)
	return ImportChange{Section: section, Op: OpAdd, Payload: string(b)}
}

// A CV that lists its jobs from old to new put them into a newest-first profile
// in that order: the current job went below the older one.
func TestBughuntImportedJobsAmongThemselves(t *testing.T) {
	job := func(company, start, end string) Experience {
		return Experience{Company: company, Start: start, End: end}
	}
	for name, c := range map[string]struct {
		have, add []Experience
		want      string
	}{
		"new to old (control)":    {[]Experience{job("A", "2010", "2012")}, []Experience{job("C", "2017", ""), job("B", "2013", "2016")}, "C B A"},
		"empty profile (control)": {nil, []Experience{job("A", "2010", "2012"), job("B", "2015", "")}, "A B"},
		"old to new":              {[]Experience{job("A", "2010", "2012")}, []Experience{job("B", "2013", "2016"), job("C", "2017", "")}, "C B A"},
		"old to new, longer list": {[]Experience{job("B", "2013", "2016"), job("A", "2010", "2012")}, []Experience{job("C", "2017", "2019"), job("D", "2020", "")}, "D C B A"},
	} {
		p := &Profile{Experience: c.have}
		Normalize(p)
		var changes []ImportChange
		for _, e := range c.add {
			changes = append(changes, newChange("experience", e))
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
	}
}

// The CV in the other language names a skill group by its confirmed
// translation: the group was added a second time.
func TestBughuntImportedSkillFindsTranslatedGroup(t *testing.T) {
	for name, c := range map[string]struct {
		group string
		want  int
	}{
		"same name (control)":   {"Programlama Dilleri", 1},
		"other group (control)": {"Muhasebe", 2},
		"translation":           {"Programming Languages", 1},
	} {
		p := &Profile{Skills: []SkillGroup{{Name: "Programlama Dilleri", NameEN: "Programming Languages", Items: []Skill{{Name: "Go"}}}}}
		Normalize(p)
		out, err := ApplyImport(p, []ImportChange{newChange("skills", map[string]any{"group": c.group, "skill": Skill{Name: "Python"}})})
		if err != nil || len(out.Skills) != c.want {
			t.Errorf("%s: %+v %v, want %d groups", name, out.Skills, err, c.want)
		}
	}
}
