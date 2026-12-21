package emailimport

import "testing"

func TestBughuntR12APerkForRole(t *testing.T) {
	for _, b := range []string{
		"We are pleased to offer you the position. We are not able to offer you visa sponsorship for this position.",
		"We are pleased to offer you the position. We cannot offer you relocation support for this role.",
		"We are pleased to offer you the position. We cannot offer you a parking place.",
	} {
		r11aClass(t, ResponseOffer, b)
	}
}
func TestBughuntR12ALongTitle(t *testing.T) {
	r11aClass(t, ResponseRejected,
		"Thank you for your interest. We are unable to offer you the Senior Software Engineer, Platform Infrastructure position.",
		"We are unable to offer you the Junior Accounts Payable and Receivable Specialist role.",
		"We are not able to offer you employment.",
		"We are not able to offer you a seat in the trainee programme.",
		"We will not be able to offer you a summer internship.")
}
func TestBughuntR12AApplicantsBefore(t *testing.T) {
	r11aClass(t, ResponseRejected,
		"Due to the high number of applicants for this position we have not selected you for an interview.",
		"With so many strong candidates for this role, we have not selected you for an interview.",
		"There were many applicants and after careful review we have not shortlisted you.",
		"Thank you to all those who applied; on this occasion you have not been selected.")
}

func TestBughuntR12APerkVariants(t *testing.T) {
	for _, neg := range []string{"We can't", "We cannot", "We won't be able to", "We are unable to", "We are not able to"} {
		for _, perk := range []string{"a company car.", "relocation support for this role.", "visa sponsorship for this position.", "a signing bonus."} {
			b := "We are pleased to offer you the position. " + neg + " offer you " + perk
			r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application", Text: b})
			if r.Kind != ResponseOffer {
				t.Errorf("%s: %s", r.Kind, b)
			}
		}
	}
}
