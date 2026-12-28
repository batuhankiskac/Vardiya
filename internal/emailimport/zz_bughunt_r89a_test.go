package emailimport

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r89aKind(m Message) string {
	r, ok := ClassifyResponse(m)
	if !ok {
		return "none"
	}
	return string(r.Kind)
}

// In a forwarded thread the newest mail is the news; an older one below
// "-----Original Message-----" or in a quote inside the quote is not.
func TestR89AForwardedThread(t *testing.T) {
	const (
		hr   = "From: Beta HR <jobs@betaklinik.com>\n"
		top  = hr + "Sent: Tuesday, January 6, 2026 10:00 AM\nTo: ayse@old.example\nSubject: RE: Interview\n\n"
		gm   = hr + "Date: Tue, 6 Jan 2026 at 10:00\nSubject: Re: Interview\nTo: <ayse@old.example>\n\n"
		wait = "Dear Ayse,\n\nThank you for coming to see us. The team is still discussing and we will come back to you next week.\n\nRegards\n\n"
		inv  = "Dear Ayse,\n\nWe would like to invite you to an interview on Monday 5 January at 10:00.\n\nRegards\n"
		rej  = "Dear Ayse,\n\nUnfortunately, your application was unsuccessful.\n\nRegards\n"
		om   = "-----Original Message-----\n"
		old  = om + hr + "Sent: Friday, January 2, 2026 10:00 AM\nTo: ayse@old.example\nSubject: Interview\n\n"
		trT  = "Kimden: Beta Klinik <ik@betaklinik.com>\nGönderildi: 6 Ocak 2026 Salı 10:00\nKime: ayse@old.example\nKonu: YNT: Mülakat\n\nSayın Ayşe,\n\nEkibimiz değerlendirmeye devam ediyor, haftaya size döneceğiz.\n\n"
		trO  = "-----Özgün İleti-----\nKimden: Beta Klinik <ik@betaklinik.com>\nGönderildi: 2 Ocak 2026 Cuma 10:00\nKime: ayse@old.example\nKonu: Mülakat\n\nSayın Ayşe,\n\nSizi 5 Ocak Pazartesi saat 10:00'da mülakata davet ediyoruz.\n"
	)
	br := func(s string) string {
		return strings.ReplaceAll(strings.NewReplacer("<", "&lt;", ">", "&gt;").Replace(s), "\n", "<br>")
	}
	apple := func(s string) string {
		return `<div>Sent from my iPhone</div><blockquote type="cite"><div>Begin forwarded message:</div>` + br(strings.Replace(gm, "Re: ", "", 1)) + s + `</blockquote>`
	}
	for _, c := range []struct{ name, want, subj, text, html string }{
		{"control: Outlook, no thread", "none", "FW: Interview", top + wait, ""},
		{"control: Outlook, refusal", "rejected", "FW: Interview", top + rej, ""},
		{"control: marker above and below", "none", "FW: Interview", om + top + wait + old + inv, ""},
		{"control: note, marker above", "rejected", "FW: Interview", "fyi\n\n" + om + top + rej, ""},
		{"control: Gmail, quoted thread", "none", "Fwd: Interview", "---------- Forwarded message ---------\n" + gm + wait + "On Fri, 2 Jan 2026 at 10:00, HR <jobs@betaklinik.com> wrote:\n> " + strings.ReplaceAll(inv, "\n", "\n> "), ""},
		{"control: Apple HTML, refusal", "rejected", "Fwd: Interview", "", apple(br(rej))},
		{"Outlook, older mail below its marker", "none", "FW: Interview", top + wait + old + inv, ""},
		{"Outlook, invited after an older refusal", "interview", "FW: Interview", top + inv + old + rej, ""},
		{"Outlook TR, older mail below its marker", "none", "İLT: Mülakat", trT + trO, ""},
		{"Gmail, older mail below its marker", "none", "Fwd: Interview", "---------- Forwarded message ---------\n" + gm + wait + old + inv, ""},
		{"employer answers above its own mail, subject FW", "none", "FW: Interview", wait + old + inv, ""},
		{"employer answers above a quote in HTML, subject FW", "none", "FW: Interview", "", "<div>" + br(wait) + "</div><blockquote>" + br(inv) + "</blockquote>"},
		{"Apple HTML, older mail in the inner quote", "none", "Fwd: Interview", "", apple(br(wait) + "<blockquote type=\"cite\">" + br(inv) + "</blockquote>")},
	} {
		if got := r89aKind(Message{Subject: c.subj, Text: c.text, HTML: c.html, From: "ayse@gmail.com"}); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// "was unsuccessful" is said of an upload or a call, and in the terms below a receipt.
func TestR89AUnsuccessfulOfSomethingElse(t *testing.T) {
	for _, c := range []struct{ want, text string }{
		{"rejected", "Unfortunately, your application for the Staff Nurse position was unsuccessful."}, // controls
		{"rejected", "We regret to inform you that on this occasion you were unsuccessful."},
		{"rejected", "We are sorry that your application is unsuccessful this time."},
		{"none", "You will receive an email if your application for the role was unsuccessful."},
		{"none", "Your application upload was unsuccessful. Please upload your CV again."},
		{"none", "Your application submission was unsuccessful. Please try again."},
		{"none", "We tried to call you today about your application but we were unsuccessful. Please give us a call."},
		{"none", "We tried to call you about your application for the Nurse position, but the call was unsuccessful. Please call us back."},
		{"received", "We received your application, but our attempt to reach you was unsuccessful. Please call us."},
		{"none", "Thank you for your interest. In the event that your application is unsuccessful, we will keep your details for six months."},
		{"none", "Thank you for your interest. Where your application is unsuccessful, we will delete your data after six months."},
		{"none", "Thank you for your interest. If we have not contacted you within three weeks of the closing date, you were unsuccessful on this occasion."},
	} {
		m := Message{Subject: "Your application", Text: "Dear Ayse,\n\n" + c.text + "\n\nKind regards", From: "hr@betaclinic.com"}
		if got := r89aKind(m); got != c.want {
			t.Errorf("%s, want %s: %s", got, c.want, c.text)
		}
	}
}

// The first interview is over, the second is ahead; the mail also refuses a similar position.
func TestR89ASecondInterviewAhead(t *testing.T) {
	const no = "Hemşire pozisyonu için başvurunuz maalesef olumsuz sonuçlanmıştır. "
	target := model.ResponseTarget{JobID: 1, Title: "Sorumlu Hemşire", Company: "Beta Klinik"}
	for _, c := range []struct{ name, want, text string }{
		{"control: only the second", "interview", "Sorumlu Hemşire pozisyonu için ikinci görüşmeniz 5 Ocak Pazartesi saat 10:00'da yapılacaktır, sizi mülakata bekliyoruz."},
		{"control: nothing ahead", "rejected", "Sorumlu Hemşire pozisyonu için geçen hafta sizi mülakata davet etmiştik."},
		{"the first is over", "interview", "Sorumlu Hemşire pozisyonu için geçen haftaki görüşmeniz tamamlandı, ikinci görüşmeniz 5 Ocak Pazartesi saat 10:00'da yapılacaktır, mülakat davetiniz ektedir."},
	} {
		m := Message{Subject: "Başvurunuz", Text: "Sayın Ayşe,\n\n" + no + c.text, From: "ik@betaklinik.com"}
		r, _ := ClassifyResponse(m)
		if got := OutcomeFor(r, m, target); string(got.Kind) != c.want {
			t.Errorf("%s: %s, want %s", c.name, got.Kind, c.want)
		}
	}
}
