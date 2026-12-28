package emailimport

import "testing"

// "you've been", "has on this occasion been": the verb stands apart from "been".
func TestR93ABeenUnsuccessful(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"rejected", "Unfortunately, you have been unsuccessful on this occasion."},
		{"rejected", "Your application has been unsuccessful on this occasion."},
		{"rejected", "Your application has unfortunately been unsuccessful."},
		{"rejected", "You have, unfortunately, been unsuccessful on this occasion."},
		{"none", "We have tried to call you about your application but have been unsuccessful. Please call us."},
		{"none", "We've been unsuccessful in contacting you. Please call us."},
		{"received", "We have received your application. If you haven't heard from us by 31 January, you've been unsuccessful."},

		{"rejected", "Unfortunately, you've been unsuccessful on this occasion."},
		{"rejected", "I'm sorry to let you know that you’ve been unsuccessful this time."},
		{"rejected", "Your application has on this occasion been unsuccessful."},
		{"rejected", "We regret to inform you that you have on this occasion been unsuccessful."},
		{"rejected", "Your application has regrettably been unsuccessful."},
	})
}

// The same news with "successful" and a short "not", or behind a full stop.
func TestR93AShortNotSuccessful(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"rejected", "Unfortunately, you have not been successful on this occasion."},
		{"rejected", "Your application was not successful this time."},
		{"none", "Your login wasn't successful. Please reset your password."},

		{"rejected", "Unfortunately, you haven't been successful on this occasion."},
		{"rejected", "I'm sorry, but you weren't successful on this occasion."},
		{"rejected", "I'm afraid your application wasn't successful on this occasion."},
		{"rejected", "Thank you for your application. Unfortunately, it was unsuccessful on this occasion."},
	})
}

// An employer answers under "Fwd:" without "we" or "you"; below stands its earlier invitation.
func TestR93AShortAnswerAboveAnInvitation(t *testing.T) {
	const head = `<div>Anfang der weitergeleiteten Nachricht:</div><div>Von: Beta Clinic &lt;hr@betaclinic.com&gt;</div><div>Betreff: Your application</div><div>Datum: 3. Januar 2027</div><div>An: ayse@example.com</div>`
	const inv = `<p>Dear Ayse,</p><p>We would like to invite you to an interview at Beta Clinic on Monday 5 January at 10:00.</p>`
	const rej = `<p>Dear Ayse,</p><p>Unfortunately, your application was unsuccessful.</p><p>Kind regards<br>Beta Clinic</p>`
	for _, c := range []struct{ want, from, note, quote string }{
		// Controls: right today.
		{"rejected", "hr@betaclinic.com", "We are sorry, the position has been filled.", inv},
		{"rejected", "hr@betaclinic.com", "Merhaba, başvurunuz olumsuz sonuçlanmıştır.", inv},
		{"rejected", "ayse@example.com", "No interview invitation, sadly", rej},
		{"interview", "ayse@example.com", "They invited me to an interview!", inv},

		{"rejected", "hr@betaclinic.com", "Dear Ayse, unfortunately the role has now been filled. Best, Anna", inv},
		{"rejected", "hr@betaclinic.com", "Merhaba Ayşe Hanım, maalesef pozisyon kapanmıştır. İyi günler.", inv},
		{"rejected", "hr@betaclinic.com", "Merhaba, başka bir aday ile devam etme kararı alınmıştır. Saygılar", inv},
		{"rejected", "hr@betaclinic.com", "Merhaba, adaylığınız olumsuz değerlendirilmiştir.", inv},
	} {
		r, _ := ClassifyResponse(Message{Subject: "Fwd: Your application", HTML: `<div>` + c.note + `</div><blockquote type="cite">` + head + c.quote + `</blockquote>`, From: c.from})
		if string(r.Kind) != c.want {
			t.Errorf("%q: %s, want %s", c.note, r.Kind, c.want)
		}
	}
}
