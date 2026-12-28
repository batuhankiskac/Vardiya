package match

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

var r68bNow = time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)

func r68bProfile(t *testing.T, education string) *profile.Profile {
	t.Helper()
	p, err := profile.Parse("schema_version: 1\nbasics: {name: A B, city: İzmir, country: TR}\neducation:\n" + education)
	if err != nil {
		t.Fatal(err)
	}
	profile.Normalize(p)
	if is := profile.Validate(p); profile.HasErrors(is) {
		t.Fatal(is)
	}
	return p
}

const (
	r68bSchool     = "  - {school: Örnek Anadolu Lisesi, degree: Lise, start: \"2019-09\", end: \"2023-06\"}\n"
	r68bUniOpen    = "  - {school: Örnek Üniversitesi, degree: Lisans, field: İşletme, start: \"2023-09\"}\n"
	r68bUni2027    = "  - {school: Örnek Üniversitesi, degree: Lisans, field: İşletme, start: \"2023-09\", end: \"2027-06\"}\n"
	r68bUniDone    = "  - {school: Örnek Üniversitesi, degree: Lisans, field: İşletme, start: \"2019-09\", end: \"2023-06\"}\n"
	r68bMasterOpen = "  - {school: Örnek Üniversitesi, degree: Yüksek Lisans, field: İşletme, start: \"2026-09\"}\n"
)

// The year of an earlier school is not the year in which the running study ends.
// Without an end date that is unknown, and an unknown value excludes no job.
func TestR68BGraduationOfARunningStudy(t *testing.T) {
	for _, c := range []struct {
		name, edu, window string
		excluded          bool
	}{
		{"school finished, university without an end", r68bSchool + r68bUniOpen, "2027 mezunları", false},
		{"bachelor finished, master without an end", r68bUniDone + r68bMasterOpen, "2028 mezunları", false},
		{"control: university without an end alone", r68bUniOpen, "2027 mezunları", false},
		{"control: the year fits", r68bSchool + r68bUni2027, "2027 mezunları", false},
		{"control: the year is known and does not fit", r68bSchool + r68bUni2027, "2025 mezunları", true},
		{"control: graduated years ago", r68bSchool + r68bUniDone, "2027 mezunları", true},
		{"control: the finished bachelor fits", r68bUniDone + r68bMasterOpen, "2023 mezunları", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := r68bProfile(t, c.edu)
			r := HardFilters(p, model.Job{Title: "Uzman Yardımcısı", Requirements: model.Requirements{GraduationWindow: c.window}}, r68bNow)
			if got := len(r.Failed) > 0; got != c.excluded {
				t.Errorf("excluded %v, want %v: %+v", got, c.excluded, r)
			}
		})
	}
	t.Run("the prompt names no year either", func(t *testing.T) {
		if s := profile.PromptText(r68bProfile(t, r68bSchool+r68bUniOpen), r68bNow); strings.Contains(s, "expected graduation 2023") {
			t.Errorf("the model is told:\n%s", s)
		}
	})
	t.Run("control: a known year is in the prompt", func(t *testing.T) {
		if s := profile.PromptText(r68bProfile(t, r68bSchool+r68bUni2027), r68bNow); !strings.Contains(s, "expected graduation 2027") {
			t.Errorf("%s", s)
		}
	})
}

// A two-year degree ends with the second year.
func TestR68BFinalYearOfAnAssociateDegree(t *testing.T) {
	for _, c := range []struct {
		name, edu string
		excluded  bool
	}{
		{"second year, no end date", "  - {school: Örnek MYO, degree: Ön Lisans, field: Muhasebe, start: \"2025-09\"}\n", false},
		{"second year by hand", "  - {school: Örnek MYO, degree: Associate degree, field: Muhasebe, class_year: 2}\n", false},
		{"control: second year, end date given", "  - {school: Örnek MYO, degree: Ön Lisans, field: Muhasebe, start: \"2025-09\", end: \"2027-06\"}\n", false},
		{"control: first year", "  - {school: Örnek MYO, degree: Ön Lisans, field: Muhasebe, start: \"2026-09\"}\n", true},
		{"control: second year of a bachelor's degree", "  - {school: Örnek Üniversitesi, degree: Lisans, field: Muhasebe, start: \"2025-09\"}\n", true},
		{"control: fourth year of a bachelor's degree", "  - {school: Örnek Üniversitesi, degree: Lisans, field: Muhasebe, start: \"2023-09\"}\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := HardFilters(r68bProfile(t, c.edu), model.Job{Title: "Muhasebe Stajyeri", EmploymentType: model.EmploymentInternship, Requirements: model.Requirements{ClassYears: "son sınıf"}}, r68bNow)
			if got := len(r.Failed) > 0; got != c.excluded {
				t.Errorf("excluded %v, want %v: %+v", got, c.excluded, r)
			}
		})
	}
}

// Two studies at the same time (double major, "ikinci üniversite"): who is in the
// fourth year of one of them is a fourth-year student, and graduates in its year.
func TestR68BTwoStudiesAtOnce(t *testing.T) {
	const (
		main   = "  - {school: Örnek Üniversitesi, degree: Lisans, field: İşletme, start: \"2023-09\", end: \"2027-06\"}\n"
		second = "  - {school: Örnek Üniversitesi, degree: Lisans (ÇAP), field: İktisat, start: \"2024-09\", end: \"2028-06\"}\n"
		open   = "  - {school: Örnek Açıköğretim, degree: Ön Lisans, field: Adalet, start: \"2026-09\"}\n"
	)
	for _, c := range []struct {
		name, edu, class, window string
		excluded                 bool
	}{
		{"double major, class year of the main study", main + second, "4. sınıf", "", false},
		{"double major, final year of the main study", main + second, "son sınıf", "", false},
		{"double major, graduation year of the main study", main + second, "", "2027 mezunları", false},
		{"second university without an end, class year of the main study", main + open, "3-4. sınıf", "", false},
		{"control: the main study alone, class year", main, "4. sınıf", "", false},
		{"control: the main study alone, graduation", main, "", "2027 mezunları", false},
		{"control: the double major itself, class year", main + second, "3. sınıf", "", false},
		{"control: the double major itself, graduation", main + second, "", "2028 mezunları", false},
		{"control: neither class year fits", main + second, "1. sınıf", "", true},
		{"control: neither graduation fits", main + second, "", "2025 mezunları", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := HardFilters(r68bProfile(t, c.edu), model.Job{Title: "Stajyer", EmploymentType: model.EmploymentInternship, Requirements: model.Requirements{ClassYears: c.class, GraduationWindow: c.window}}, r68bNow)
			if got := len(r.Failed) > 0; got != c.excluded {
				t.Errorf("excluded %v, want %v: %+v", got, c.excluded, r.Failed)
			}
		})
	}
}
