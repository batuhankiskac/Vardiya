package profile

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

type r32bRunner struct{ user string }

func (r *r32bRunner) Run(_ context.Context, _ llm.Task, q llm.Request) (llm.Response, error) {
	r.user = q.User
	return llm.Response{JSON: json.RawMessage(`{"items":[{"key":"skills[0].items[0].name","text":"Accounting"}]}`)}, nil
}

// "Muhasebe" is one ASCII word like "Python", but it has a translation.
func TestBughuntR32BTurkishSkillIsTranslated(t *testing.T) {
	p := New()
	p.Skills = []SkillGroup{{Name: "Beceriler", NameEN: "Skills", Items: []Skill{{Name: "Muhasebe"}, {Name: "Python"}}}}
	r := &r32bRunner{}
	got, err := ProposeLabels(context.Background(), r, p, "en", func(s string) bool { return s == "Python" })
	if err != nil || len(got) != 1 || got[0].Text != "Accounting" {
		t.Errorf("proposals %+v, %v", got, err)
	}
	if strings.Contains(r.user, "Python") {
		t.Error("a technology name was sent")
	}
}

func TestBughuntR32BLicenceClass(t *testing.T) {
	for in, want := range map[string]string{
		"B sınıfı": "B", "Class B": "B", "B Sınıf": "B", "B, C SINIFI": "B, C", "b class": "b", "B": "B", "SRC-2": "SRC-2", "": "",
		"1. sınıf": "1. sınıf", "Sınıf öğretmenliği": "Sınıf öğretmenliği",
	} {
		p := New()
		p.Licences = []Licence{{Name: "Sürücü belgesi", Class: in}}
		Normalize(p)
		if got := p.Licences[0].Class; got != want {
			t.Errorf("class %q -> %q, want %q", in, got, want)
		}
	}
}
