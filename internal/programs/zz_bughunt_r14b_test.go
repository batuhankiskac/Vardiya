package programs

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Only the deadline of 2026 was entered; in December 2026 the next season is
// not "running" until March 2027.
func TestBughuntR14BCloseOnlyWindowNextYear(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	p := Program{ID: 1, Windows: []Window{{Year: 2026, Close: "2026-03-31", Confidence: Verified}}}
	w := NextWindow(p, now)
	if s := w.StateAt(now); s == StateOpen {
		t.Errorf("one day after the deadline: window %+v state %q", w, s)
	}
}

func TestBughuntR14BGraduatedThisYear(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	pr := &profile.Profile{Education: []profile.Education{{School: "Örnek Üniversitesi", Degree: "Lisans", Start: "2022", End: "2026"}}}
	if pr.Stage(now) != profile.StageNewGrad {
		t.Fatal("setup")
	}
	who := PersonFrom(pr, now)
	if e := Check(Program{Classes: []int{3, 4}}, who); e.Verdict != Ineligible {
		t.Errorf("graduate of 2026 in December 2026, program for 3rd-4th year: %+v (person %+v)", e, who)
	}
	if e := Check(Program{NewGradOK: true}, who); e.Verdict != Eligible {
		t.Errorf("same graduate, program for new graduates: %+v", e)
	}
}

// Newest first, start dates not given: the university counts, not the school.
func TestBughuntR14BEducationWithoutStart(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	pr := &profile.Profile{Education: []profile.Education{
		{School: "Örnek Üniversitesi", Degree: "Lisans", Field: "Bilgisayar Mühendisliği", End: "2028-06", GPA: 2.1, GPAScale: 4, ClassYear: 3},
		{School: "Örnek Lisesi", Degree: "Lise", End: "2023-06", GPA: 95, GPAScale: 100},
	}}
	who := PersonFrom(pr, now)
	if who.Field != "Bilgisayar Mühendisliği" || who.GPA > 2.2 {
		t.Errorf("person = %+v", who)
	}
	if e := Check(Program{Classes: []int{3}, MinGPA: 3}, who); e.Verdict != Ineligible {
		t.Errorf("GPA 2.10, program asks 3.00: %+v", e)
	}
}

// A 2nd-year student and a program for new graduates only.
func TestBughuntR14BStudentAndNewGradOnly(t *testing.T) {
	e := Check(Program{NewGradOK: true}, Person{Student: true, ClassYear: 2})
	if len(e.Reasons) > 0 && e.Reasons[0] == i18n.L("programs.elig.noClass") {
		t.Errorf("class year 2 is known, answer: %+v", e)
	}
}

func TestBughuntR14BSummerIsNotSoftware(t *testing.T) {
	p := Program{Company: "Örnek", Name: "Dijital Yazılım Kampı Yaz Stajı", Type: TypeSummer}
	if _, _, ok := BestMatch([]Program{p}, p.Company, "Yazılım Yaz Stajı"); !ok {
		t.Error("the summer posting lost its badge")
	}
	if _, s, ok := BestMatch([]Program{p}, p.Company, "Kıdemli Yazılım Geliştirici"); ok {
		t.Errorf("senior developer job carries the badge of the summer internship (%.2f)", s)
	}
}
