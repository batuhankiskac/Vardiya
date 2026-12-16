package programs

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestCheck(t *testing.T) {
	summer := Program{Classes: []int{3, 4}}
	cases := []struct {
		name string
		p    Program
		who  Person
		want Verdict
	}{
		{"class ok", summer, Person{Student: true, ClassYear: 3}, Eligible},
		{"class too low", summer, Person{Student: true, ClassYear: 2}, Ineligible},
		{"profile empty never excludes", summer, Person{}, Unknown},
		{"graduate vs student program", summer, Person{Graduated: true}, Ineligible},
		{"graduate vs new grad program", Program{Classes: []int{4}, NewGradOK: true}, Person{Graduated: true}, Eligible},
		{"gpa below", Program{Classes: []int{3}, MinGPA: 3.0}, Person{Student: true, ClassYear: 3, GPA: 2.7}, Ineligible},
		{"gpa unknown", Program{Classes: []int{3}, MinGPA: 3.0}, Person{Student: true, ClassYear: 3}, Unknown},
		{"gpa ok", Program{Classes: []int{3}, MinGPA: 3.0}, Person{Student: true, ClassYear: 3, GPA: 3.4}, Eligible},
		{"no requirements known", Program{}, Person{Student: true, ClassYear: 2}, Unknown},
		{"dept mismatch is unknown", Program{Classes: []int{3}, Departments: []string{"Makine"}}, Person{Student: true, ClassYear: 3, Field: "Bilgisayar Mühendisliği"}, Unknown},
		{"dept match", Program{Classes: []int{3}, Departments: []string{"Elektrik-Elektronik"}}, Person{Student: true, ClassYear: 3, Field: "Elektrik-Elektronik Mühendisliği"}, Eligible},
	}
	for _, c := range cases {
		if got := Check(c.p, c.who); got.Verdict != c.want {
			t.Errorf("%s: got %v (%v) want %v", c.name, got.Verdict, got.Reasons, c.want)
		}
	}
}

func TestPersonFrom(t *testing.T) {
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	if who := PersonFrom(nil, now); who != (Person{}) {
		t.Fatalf("nil profile: %+v", who)
	}
	pr := &profile.Profile{Education: []profile.Education{{School: "X", Field: "Bilgisayar Mühendisliği", Start: "2023-09", End: "2027-06", GPA: 3.0, GPAScale: 4}}}
	who := PersonFrom(pr, now)
	if !who.Student || who.ClassYear != 4 || who.GPA != 3.0 || who.Field == "" {
		t.Fatalf("student: %+v", who)
	}
	pr = &profile.Profile{Education: []profile.Education{{School: "X", Start: "2018-09", End: "2022-06", GPA: 80, GPAScale: 100}}}
	who = PersonFrom(pr, now)
	if who.Student || !who.Graduated || who.GPA < 3.19 || who.GPA > 3.21 {
		t.Fatalf("graduate: %+v", who)
	}
}
