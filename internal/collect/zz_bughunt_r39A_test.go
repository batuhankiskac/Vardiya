package collect

import "testing"

// "Staff" is a level in technical titles wherever it stands, and none elsewhere.
func TestBughuntR39AStaffLevel(t *testing.T) {
	for title, want := range map[string]string{
		"Staff+ Software Engineer": "senior", "Software Engineer, Staff": "senior", "Staff, Data Scientist": "senior", "Staff R&D Engineer": "senior",
		"Staff Full Stack Software Development Engineer": "senior", "Staff Engineer": "senior", "Staff Site Reliability Engineer": "senior",
		"Staff Nurse": "", "Kitchen Staff": "", "Staff Accountant": "", "Bar Staff (Part Time)": "", "Engineering Staff Assistant": "",
		"Software Engineer": "", "Staff Engineering Manager": "manager",
	} {
		if got := ClassifySeniority(title, ""); got != want {
			t.Errorf("%s: %q, want %q", title, got, want)
		}
	}
}
