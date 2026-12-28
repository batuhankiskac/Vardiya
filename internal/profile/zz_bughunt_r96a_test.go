package profile

import (
	"slices"
	"testing"
)

func r96aJob(id, role string, bullets ...string) Experience {
	e := Experience{ID: id, Company: "Örnek Clinic", Role: role, Start: "2019-03", End: "2021-05"}
	for _, b := range bullets {
		e.Bullets = append(e.Bullets, Bullet{Text: b})
	}
	return e
}

func r96aCV(role string, bullets ...string) map[string]any {
	return r95bJob("Örnek Clinic", role, "2019-03", "2021-05", bullets...)
}

func r96aBoth(a, b map[string]any) map[string]any {
	return map[string]any{"experience": append(a["experience"].([]any), b["experience"].([]any)...)}
}

// A Turkish name in an English bullet does not make it Turkish: what is new stays ticked.
func TestR96ANameIsNoOtherLanguage(t *testing.T) {
	for _, c := range []struct {
		name, have, cv string
		dup            bool
	}{
		{"control: no name", "Served 200 guests a day with a team of six", "Opened a second branch in Izmir and led it", false},
		{"control: both Turkish", "Yeni çalışanları eğitti", "Kadıköy şubesini açtı", false},
		{"control: another language", "Satış ekibini yönetti ve yeni çalışanları eğitti", "Opened a second branch and trained the staff", true},

		{"the name in the profile", "Served 200 guests a day in Beşiktaş", "Trained the new staff for the summer season", false},
		{"the name in the CV", "Trained the new staff for the summer season", "Opened a second branch in Kadıköy", false},
	} {
		got := r95bPropose(t, &Profile{Experience: []Experience{r96aJob("exp.a", "Nurse", c.have)}}, r96aCV("Nurse", c.cv))
		if len(got) != 2 || got[1].Duplicate != c.dup {
			t.Errorf("%s: %+v, want duplicate %v", c.name, got[1:], c.dup)
		}
	}
}

// Two posts at one employer in the same months, both retitled by hand: each keeps its bullets.
func TestR96ATwoPostsRetitled(t *testing.T) {
	cv := r96aBoth(r96aCV("Lecturer", "Taught 4 courses a term"), r96aCV("Course Coordinator", "Planned the timetable of 12 teachers"))
	apply := func(cur *Profile) *Profile {
		var on []ImportChange
		for _, c := range r95bPropose(t, cur, cv) {
			if !c.Duplicate && c.Old == "" {
				on = append(on, c)
			}
		}
		out, err := ApplyImport(cur, on)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	texts := func(e Experience) (s []string) {
		for _, b := range e.Bullets {
			s = append(s, b.Text)
		}
		return s
	}
	// Control: one of the two has its old title.
	out := apply(&Profile{Experience: []Experience{r96aJob("exp.a", "Lecturer"), r96aJob("exp.b", "Planner")}})
	if len(out.Experience) != 2 || !slices.Equal(texts(out.Experience[0]), []string{"Taught 4 courses a term"}) || !slices.Equal(texts(out.Experience[1]), []string{"Planned the timetable of 12 teachers"}) {
		t.Errorf("control: %+v", out.Experience)
	}
	// One post in the profile: the second of the CV is not "already there" as well.
	out = apply(&Profile{Experience: []Experience{r96aJob("exp.a", "Academic")}})
	if len(out.Experience) != 2 || len(out.Experience[0].Bullets) > 1 {
		t.Errorf("one post retitled: the bullets of both posts are in one job: %+v", out.Experience)
	}
	out = apply(&Profile{Experience: []Experience{r96aJob("exp.a", "Academic"), r96aJob("exp.b", "Planner")}})
	if len(out.Experience) != 2 || len(out.Experience[0].Bullets) != 1 || len(out.Experience[1].Bullets) != 1 {
		t.Errorf("both retitled: %+v", out.Experience)
	}
}
