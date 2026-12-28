package emailimport

import "testing"

func r90aRun(t *testing.T, rows []struct{ want, text string }) {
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

// "You were unsuccessful" is a refusal without "on this occasion" before it, too.
func TestR90AYouWereUnsuccessful(t *testing.T) {
	r90aRun(t, []struct{ want, text string }{
		{"rejected", "On this occasion you were unsuccessful."}, // controls
		{"none", "Thank you for your interest. If we have not contacted you within three weeks of the closing date, you were unsuccessful on this occasion."},
		{"none", "We tried to call you today about your application but we were unsuccessful. Please give us a call."},
		{"rejected", "Unfortunately you were unsuccessful this time."},
		{"rejected", "I am writing to let you know that you were unsuccessful on this occasion."},
		{"rejected", "Following your recent interview for the Staff Nurse position, you were unsuccessful on this occasion."},
		{"rejected", "Thank you for attending the interview for the Staff Nurse position. We are sorry to say that you were unsuccessful at interview."},
		{"rejected", "I am afraid you were unsuccessful on this occasion."},
		{"rejected", "Thank you for applying for the Staff Nurse post. After shortlisting we have to let you know that you were unsuccessful."},
		{"rejected", "We received your application for the Staff Nurse position. Having read it with care, you were unsuccessful on this occasion."},
	})
}

// "but", "our", "call" and "regarding" stand in refusals as well.
func TestR90ATheirApplicationAfterAll(t *testing.T) {
	r90aRun(t, []struct{ want, text string }{
		{"rejected", "Your application for the role of Staff Nurse was unsuccessful."}, // controls
		{"none", "Your application upload was unsuccessful. Please upload your CV again."},
		{"none", "We tried to call you about your application for the Nurse position, but the call was unsuccessful. Please call us back."},
		{"received", "We received your application, but our attempt to reach you was unsuccessful. Please call us."},
		{"rejected", "Thank you for your application for the post of Staff Nurse, but on this occasion you were unsuccessful."},
		{"rejected", "I am writing regarding your application for the Staff Nurse position to let you know that on this occasion you were unsuccessful."},
		{"rejected", "Your application for the role of Staff Nurse at our Leeds hospital was unsuccessful."},
		{"rejected", "Your application for the Call Centre Agent position was unsuccessful."},
		{"rejected", "Your application submitted on 5 January was unsuccessful."},
		{"rejected", "Your application, reference 12345, was unsuccessful."},
		{"rejected", "Your application on this occasion was unsuccessful."},
	})
}

// The iPhone quotes the head and the text of a forwarded mail one after the other, and a
// phone set to German writes a head that is not known.
func TestR90AForwardedFromAPhone(t *testing.T) {
	const (
		en  = `<b>From:</b> Beta HR &lt;jobs@betaklinik.com&gt;<br><b>Date:</b> 6 January 2026 at 10:00:00 GMT<br><b>To:</b> ayse@old.example<br><b>Subject:</b> <b>Re: Your application</b>`
		de  = `<b>Von:</b> Beta HR &lt;jobs@betaklinik.com&gt;<br><b>Datum:</b> 6. Januar 2026 um 10:00:00 MEZ<br><b>An:</b> ayse@old.example<br><b>Betreff:</b> <b>Your application</b>`
		rej = `<p>Dear Ayse,</p><p>Unfortunately, your application was unsuccessful.</p><p>Regards</p>`
		inv = `<p>Dear Ayse,</p><p>We would like to invite you to an interview on Monday 5 January at 10:00.</p>`
		old = `<div>On 2 Jan 2026, at 10:00, Ayse wrote:<br></div><blockquote type="cite"><p>Dear Sir, please find my CV attached.</p></blockquote>`
	)
	ios := func(top, head, body string) string {
		return `<div dir="ltr">` + top + `</div><blockquote type="cite"><div dir="ltr">` + head + `<br><br></div></blockquote><blockquote type="cite"><div dir="ltr">` + body + `</div></blockquote>`
	}
	const topEN, topDE = "Sent from my iPhone<br><br>Begin forwarded message:<br><br>", "Von meinem iPhone gesendet<br><br>Anfang der weitergeleiteten Nachricht:<br><br>"
	for _, c := range []struct{ name, want, html string }{
		{"control: iPhone, refusal", "rejected", ios(topEN, en, rej)},
		{"control: Mac, refusal above a quote", "rejected", `<div>Sent from my Mac</div><blockquote type="cite">` + en + `<br>` + rej + old + `</blockquote>`},
		{"iPhone, refusal above a quote", "rejected", ios(topEN, en, rej+old)},
		{"iPhone, invitation above a quote", "interview", ios(topEN, en, inv+old)},
		{"iPhone in German, refusal", "rejected", ios(topDE, de, rej)},
		{"note above a quote without a head", "rejected", `<div>see below</div><blockquote>` + rej + `</blockquote>`},
	} {
		if got := r89aKind(Message{Subject: "Fwd: Your application", HTML: c.html, From: "ayse@gmail.com"}); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
