package profile

import (
	"context"
	"strings"
	"testing"
)

// Round 63, reviewer B: "strengthen bullets".

const r63bYAML = `basics: {name: Deniz Kaya}
experience:
  - id: exp.a
    company: Acme
    role: Developer
    start: 2022-01
    bullets:
      - {id: exp.a.b1, text: "Built internal JavaScript pages and good reports."}
`

func r63bTech(t *testing.T, tech string, qa ...QA) []string {
	t.Helper()
	p, err := Parse(r63bYAML)
	if err != nil {
		t.Fatal(err)
	}
	r := &scripted{answers: map[string]string{"strengthen_bullets": `{"bullets":[{"id":"exp.a.b1","text":"Built internal pages and reports.","tech":["` + tech + `"]}]}`}}
	props, err := Strengthen(context.Background(), r, p, []BulletAnswers{{ID: "exp.a.b1", Answers: qa}})
	if err != nil || len(props) != 1 {
		t.Fatalf("%v %v", props, err)
	}
	if _, err := AddStrengthened(p, props); err != nil {
		t.Fatal(err)
	}
	return p.Experience[0].Bullets[1].Tech // what is stored
}

// A tool the model only asked about, or whose name is a part of another word, is
// stored as a fact of the user.
func TestR63BInventedTech(t *testing.T) {
	for _, c := range []struct {
		name, tech string
		qa         QA
		want       bool
	}{
		{"asked about, answered no", "Kubernetes", QA{"Did you deploy it with Kubernetes or Docker?", "No, I copied files by hand"}, false},
		{"part of another word: Java in JavaScript", "Java", QA{"How many users?", "about 40"}, false},
		{"part of another word: Go in good", "Go", QA{"How many users?", "about 40"}, false},
		{"part of another word: R", "R", QA{"How many users?", "about 40"}, false},
		{"control: not named anywhere", "Terraform", QA{"How many users?", "about 40"}, false},
		{"control: named in the bullet", "JavaScript", QA{"How many users?", "about 40"}, true},
		{"control: named in the answer", "Docker", QA{"Which tools?", "Docker and Jenkins"}, true},
		{"control: C++ in the answer", "C++", QA{"Which tools?", "C++, Qt"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := r63bTech(t, c.tech, c.qa)
			if (len(got) == 1) != c.want {
				t.Errorf("stored tech = %q, want kept = %v (%s)", strings.Join(got, ", "), c.want, c.qa)
			}
		})
	}
}
