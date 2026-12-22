package sources

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR7AHNInternAfterNo(t *testing.T) {
	for _, s := range []string{
		"Acme | Software Engineer, Interns | Berlin | ONSITE (no remote), interns welcome",
		"Acme | Software Engineer | Berlin | ONSITE<p>We do not sponsor visas, but interns are welcome to apply.",
		"Acme | Berlin | ONSITE<p>No visa sponsorship, internships available for students.",
		"Acme | Berlin | ONSITE<p>We can't wait to meet our summer interns!",
	} {
		j, ok := ParseHNComment(hnItem{ID: 7, Text: s, CreatedAt: "2026-12-02T10:00:00Z"})
		if !ok || j.EmploymentHint != model.EmploymentInternship {
			t.Errorf("%q: hint %q ok=%v", s, j.EmploymentHint, ok)
		}
	}
}
