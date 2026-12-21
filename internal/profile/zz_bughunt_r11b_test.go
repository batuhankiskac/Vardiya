package profile

import (
	"strings"
	"testing"
	"time"
)

// Studies ended in June 2026; in December 2026 the prompts must not call the
// candidate a current student because the class year was once typed in.
func TestBughuntR11BGraduateWithClassYear(t *testing.T) {
	p, err := Parse(`
basics: {name: Ayşe Örnek, email: a@example.com}
education:
  - {id: edu.x, school: Örnek Üniversitesi, degree: Lisans, field: Bilgisayar Mühendisliği, start: 2022-09, end: 2026-06, class_year: 4}
`)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	t.Logf("stage %q student %v", p.Stage(now), p.StudentMode(now))
	if cy, ok := ClassYearAt(p, now); ok {
		t.Errorf("a graduate of June 2026 still has class year %d in December", cy)
	}
	if txt := PromptText(p, now); strings.Contains(txt, "currently a student") {
		t.Errorf("prompt calls a graduate a student:\n%s", txt)
	}
}

// No start date, studies end in 2028.
func TestBughuntR11BFutureGraduationIsNotGraduated(t *testing.T) {
	p, err := Parse(`
basics: {name: Ayşe Örnek, email: a@example.com}
education:
  - {id: edu.x, school: Örnek Üniversitesi, degree: Lisans, field: Bilgisayar Mühendisliği, end: 2028-06}
`)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	txt := PromptText(p, now)
	t.Logf("stage %q student %v\n%s", p.Stage(now), p.StudentMode(now), txt)
	if strings.Contains(txt, "graduated 2028") {
		t.Errorf("a student who finishes in 2028 is described as graduated")
	}
	if !p.StudentMode(now) {
		t.Errorf("not a student: stage %q", p.Stage(now))
	}
}
