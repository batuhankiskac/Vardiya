package emailimport

import "testing"

func r91aRun(t *testing.T, rows []struct{ want, text string }) {
	t.Helper()
	for _, c := range rows {
		got := "none"
		if r, ok := ClassifyResponse(Message{Subject: "Staff Nurse", Text: "Dear Ayse,\n\n" + c.text + "\n\nKind regards\nBeta Clinic", From: "hr@betaclinic.com"}); ok {
			got = string(r.Kind)
		}
		if got != c.want {
			t.Errorf("%s, want %s: %s", got, c.want, c.text)
		}
	}
}

// An earlier refusal named in a mail about something new is not the news.
func TestR91AEarlierRefusalIsNoNews(t *testing.T) {
	r91aRun(t, []struct{ want, text string }{
		{"rejected", "Unfortunately you were unsuccessful this time."}, // controls
		{"rejected", "We appreciate the time you took, and I am sorry you were unsuccessful this time."},
		{"none", "You applied to us in 2024 and were unsuccessful. We have a new role that may suit you."},
		{"interview", "You were unsuccessful in 2024, but we would like to invite you to an interview on Monday 5 January at 10:00."},
		{"none", "Although you were unsuccessful last time, we now have a new opening and would like you to apply."},
		{"none", "Last year you were unsuccessful, but we kept your CV and have a new vacancy for you."},
		{"none", "Our records show that you were unsuccessful in a previous application. We are hiring again for this role, apply now."},
		{"none", "How did we do? Tell us about your experience, even though you were unsuccessful."},
	})
}

// General terms in an acknowledgement.
func TestR91ANoNewsByADate(t *testing.T) {
	r91aRun(t, []struct{ want, text string }{
		{"received", "We have received your application. If you have not heard from us by 10 January you have been unsuccessful."}, // controls
		{"received", "We have received your application. No reply within three weeks means you were unsuccessful."},
		{"received", "We have received your application. If you hear nothing by 10 January, you are unsuccessful."},
		{"received", "We have received your application. Unless you hear from us within 14 days, your application has been unsuccessful."},
	})
}

// What failed is a call or an upload.
func TestR91AAttemptIsNoRefusal(t *testing.T) {
	r91aRun(t, []struct{ want, text string }{
		{"none", "Your application upload was unsuccessful. Please upload your CV again."}, // controls
		{"none", "You were unsuccessful in uploading your documents."},
		{"none", "It looks like you were unsuccessful in submitting your application."},
		{"none", "Our attempts to reach you about your application were unsuccessful."},
		{"none", "I tried to phone you today regarding your application, however I was unsuccessful."},
		{"none", "The upload of your application was unsuccessful. Please try again."},
	})
}

// Refusals that are missed.
func TestR91AMissedRefusals(t *testing.T) {
	r91aRun(t, []struct{ want, text string }{
		{"rejected", "Your application for the role of Staff Nurse was unsuccessful."}, // control
		{"rejected", "Your application for the job as a Staff Nurse was unsuccessful."},
		{"rejected", "Your application to work as a Nurse in our Leeds hospital was unsuccessful."},
		{"rejected", "We have now filled the position. This means that you were unsuccessful on this occasion."},
	})
}

// An employer answers in few words under "FW:", above the older mail.
func TestR91AShortAnswerUnderFW(t *testing.T) {
	const inv = `We would like to invite you to an interview on Monday 5 January at 10:00.`
	const rej = `<div>Unfortunately, your application was unsuccessful.</div>`
	for _, c := range []struct{ name, want, html string }{
		{"control: note above what is passed on", "rejected", `<div>see below</div><blockquote>` + rej + `</blockquote>`},
		{"control: longer answer", "interview", `<p>Dear Ayse, thank you for your patience.</p><p>` + inv + `</p><blockquote>` + rej + `</blockquote>`},
		{"short answer", "interview", `<p>` + inv + `</p><blockquote>` + rej + `</blockquote>`},
	} {
		got := "none"
		if r, ok := ClassifyResponse(Message{Subject: "FW: Your application", HTML: c.html, From: "hr@betaclinic.com"}); ok {
			got = string(r.Kind)
		}
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
