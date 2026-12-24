package roles

import "testing"

// From round 32: "customer care" won over the profession in the title.
func TestBughuntR33ACareTitles(t *testing.T) {
	for title, want := range map[string]string{
		"Customer Care Developer": Software, "Data Analyst - Customer Care": Data, "Customer Care Trainer": Education,
		"Customer Care Assistant": CustomerSvc, "Customer Care Representative": CustomerSvc, "Care Assistant": Healthcare,
		"Senior Support Worker": Healthcare, "Mental Health Support Worker": Healthcare, "IT Support Worker": DevOps, "Production Support Worker": Manufacturing,
	} {
		if got := FromTitle(title, ""); got != want {
			t.Errorf("%s: %q, want %q", title, got, want)
		}
	}
}
