package emailimport

import "testing"

// Regression: the bare "unable to offer" left the rejection list.
func TestBughuntR13ADeclinedInterviewWording(t *testing.T) {
	r11aClass(t, ResponseRejected,
		"After careful review we are unable to offer you a second interview.",
		"Thank you for applying. We are not able to offer you a phone interview.",
		"Thank you for applying. We cannot offer an interview on this occasion.",
		"Thank you for applying. We are unable to offer an interview to every applicant and will not take your application further.",
		"Thank you for your application. We are unable to offer you further consideration.",
		"Thank you for your application. We are unable to offer you a place at the assessment centre.",
		"Thank you for your application. We are unable to offer you an initial interview for this role.",
		"Thank you for your application. We are unable to offer you anything at this time.",
		"Thank you for your application. We are unable to offer you a role.",
	)
}

func TestBughuntR13APositiveWithLimit(t *testing.T) {
	r11aClass(t, ResponseInterview,
		"We would like to invite you to an interview. Please note that we cannot offer this role remotely.",
		"We would like to invite you to an interview. Please note that we are not able to offer this position on a part-time basis.")
	r11aClass(t, ResponseOffer,
		"We are pleased to offer you the position. We cannot offer the salary you asked for this role, but we can review it after six months.",
		"We are pleased to offer you the position. We are not able to offer this role fully remote.",
		"We are pleased to offer you the position. We cannot offer the start date you requested for this position.",
		"We are pleased to offer you a fixed-term contract for the Data Analyst position. We cannot offer you a permanent contract at this point.")
}
