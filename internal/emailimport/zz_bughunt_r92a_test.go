package emailimport

import "testing"

func r92aRun(t *testing.T, rows []struct{ want, text string }) {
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

// "in the last round" is a stage of this process, not an earlier application.
func TestR92ALastStageIsThisProcess(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"rejected", "Thank you for attending your interview. I am sorry to say you were unsuccessful in the final round."},
		{"none", "Our records show that you were unsuccessful in a previous application. We are hiring again for this role, apply now."},
		{"none", "You were unsuccessful last year, but we have a new role that may suit you."},
		{"interview", "You were unsuccessful for the previous role, but we would like to invite you to an interview on Monday 5 January at 10:00."},

		{"rejected", "Thank you for attending your interview. I am sorry to say you were unsuccessful in the last round."},
		{"rejected", "Thank you for your time last week. Your application was unsuccessful in the last stage of the selection process."},
		{"rejected", "I am sorry to tell you that you were unsuccessful in your last interview with us."},
		{"rejected", "Thank you for applying. I am sorry to say that you were unsuccessful in the previous stage and will not go on to the interview."},
	})
}

// The early returns skip the decision that stands in the same sentence.
func TestR92ANewDecisionBesideTheOldOne(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"rejected", "The position has now been filled."},
		{"rejected", "You were unsuccessful in the final round and the position has now been filled."},
		{"none", "You applied to us in 2024 and were unsuccessful. We have a new role that may suit you."},

		{"rejected", "You were unsuccessful in the previous round, so we will not be taking your application further."},
		{"rejected", "You were unsuccessful last year and unfortunately you were unsuccessful again this year."},
		{"rejected", "I am sorry you have not heard from us sooner, but your application was unsuccessful."},
		{"rejected", "We could not reach you by phone, there was no answer, so I am writing to say that your application was unsuccessful."},
		{"rejected", "Thank you for your call about your application, which was unsuccessful on this occasion."},
	})
}

// Whoever phones in vain is the subject, also without "attempts".
func TestR92ACallInVainIsNoRefusal(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"none", "Our attempts to reach you about your application were unsuccessful. Please call us."},
		{"none", "I tried to phone you today regarding your application, however I was unsuccessful."},
		{"none", "We have tried to call you about your application but have been unsuccessful. Please call us."},
		{"rejected", "Your application has been unsuccessful."},
		{"rejected", "Your application was carefully considered but was unsuccessful."},
		{"rejected", "I tried to call you, but your application was unsuccessful."},

		{"none", "I have tried to call you several times but have been unsuccessful. Please call me back."},
		{"none", "I tried to call you about your application today but was unsuccessful. Please call me back."},
		{"none", "We tried to reach you today about your application, but were unsuccessful. Please call us."},
		{"interview", "I tried to phone you today about your application but was unsuccessful, so I am writing to invite you to an interview on Monday 5 January at 10:00."},
	})
}

// "the application was" follows a verb of sending, or stands in terms on data.
func TestR92ATheApplication(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"rejected", "I am writing to let you know that the application was unsuccessful."},
		{"none", "The upload of your application was unsuccessful. Please try again."},
		{"received", "We have received your application. If the application is unsuccessful, your data will be deleted after 6 months."},

		{"received", "We have received your application. In the case that the application is unsuccessful, your data will be deleted after 6 months."},
		{"received", "We have received your application. We may keep your CV for future vacancies in the case the application is unsuccessful."},
		{"none", "Submitting the application was unsuccessful. Please try again."},
		{"none", "Your attempt to submit the application was unsuccessful. Please try again."},
	})
}

// The user passes on a mail with a note about it, the head of the quote is German.
func TestR92ANoteOfTheUserAboveAForward(t *testing.T) {
	const head = `<div>Anfang der weitergeleiteten Nachricht:</div><div>Von: Beta Clinic &lt;hr@betaclinic.com&gt;</div><div>Betreff: Your application</div><div>Datum: 3. Januar 2027</div><div>An: ayse@example.com</div>`
	const rej = `<p>Dear Ayse,</p><p>Unfortunately, your application was unsuccessful.</p><p>Kind regards<br>Beta Clinic</p>`
	const inv = `<p>Dear Ayse,</p><p>We would like to invite you to an interview at Beta Clinic on Monday 5 January at 10:00.</p>`
	for _, c := range []struct{ want, note, quote string }{
		{"rejected", "see below", rej}, // controls
		{"interview", "I got an interview!", inv},
		{"rejected", "No interview invitation, sadly", rej},
		{"rejected", "So no job offer this time", rej},
		{"rejected", "Mülakat daveti beklerken bu geldi", rej},
		{"interview", "They invited me to an interview!", inv},
	} {
		r, _ := ClassifyResponse(Message{Subject: "Fwd: Your application", HTML: `<div>` + c.note + `</div><blockquote type="cite">` + head + c.quote + `</blockquote>`, From: "ayse@example.com"})
		if string(r.Kind) != c.want || c.want == "interview" && r.Company == "" {
			t.Errorf("%q: %s from %q, want %s", c.note, r.Kind, r.Company, c.want)
		}
	}
}
