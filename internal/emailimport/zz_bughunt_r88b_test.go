package emailimport

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A mail the user forwards from another mailbox is news, whatever the mail program calls
// a forward and whether a line of the user (or of the phone) stands above it.
func TestBughuntR88BForwarded(t *testing.T) {
	const en = "From: Beta Klinik HR <jobs@betaklinik.com>\nSent: Monday, January 5, 2026 10:00 AM\nTo: ayse@old.example\nSubject: Application Electrician\n\nDear Ayse,\n\nWe regret to inform you that your application for the Electrician position at Beta Klinik was unsuccessful.\n\nRegards"
	const tr = "Kimden: Beta Klinik <ik@betaklinik.com>\nGönderildi: 5 Ocak 2026 Pazartesi 10:00\nKime: ayse@old.example\nKonu: Başvurunuz\n\nSayın Ayşe,\n\nBeta Klinik Electrician pozisyonuna yaptığınız başvuru maalesef olumsuz sonuçlanmıştır.\n\nSaygılarımızla"
	const note = "Sent from my phone\n\n"
	targets := []model.ResponseTarget{{JobID: 7, Title: "Electrician", Company: "Beta Klinik", CompanySlug: "beta-klinik", State: "applied"}}
	for _, c := range []struct{ name, subj, text string }{
		{"control: Outlook EN, nothing above", "FW: Application Electrician", "-----Original Message-----\n" + en},
		{"control: head only, note above", "FW: Application Electrician", note + en},
		{"control: Gmail, note above", "Fwd: Application Electrician", note + "---------- Forwarded message ---------\n" + strings.Replace(en, "Sent:", "Date:", 1)},
		{"control: Apple Mail, plain", "Fwd: Application Electrician", note + "Begin forwarded message:\n\n" + strings.Replace(en, "Sent:", "Date:", 1)},
		{"control: TR text sent directly", "Başvurunuz", tr[strings.Index(tr, "Sayın"):]},
		{"control: TR text under Fwd", "Fwd: Başvurunuz", note + tr},
		{"Outlook EN, note above", "FW: Application Electrician", note + "-----Original Message-----\n" + en},
		{"Outlook TR, no marker", "İLT: Başvurunuz", tr},
		{"Outlook TR, no marker, note above", "İLT: Başvurunuz", "Telefonumdan gönderildi\n\n" + tr},
		{"Outlook TR, nothing above", "İLT: Başvurunuz", "-----Özgün İleti-----\n" + tr},
		{"Gmail TR, note above", "Fwd: Başvurunuz", "Telefonumdan gönderildi\n\n---------- İletilen ileti ---------\n" + tr},
		{"Apple Mail, quoted lines", "Fwd: Application Electrician", note + "Begin forwarded message:\n\n> " + strings.ReplaceAll(strings.Replace(en, "Sent:", "Date:", 1), "\n", "\n> ")},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := Message{Subject: c.subj, Text: c.text, From: "ayse@gmail.com", FromName: "Ayse"}
			if strings.HasPrefix(c.name, "control: TR text sent") {
				m.From, m.FromName = "ik@betaklinik.com", "Beta Klinik"
			}
			r, ok := ClassifyResponse(m)
			if !ok || r.Kind != ResponseRejected {
				t.Fatalf("ok=%v kind=%q, want rejected (IsForward=%v)", ok, r.Kind, IsForward(m))
			}
			if strings.Contains(c.text, "Kimden:") || m.From != "ayse@gmail.com" {
				return // the Turkish text does not name the employer in a sentence
			}
			if tg, matched, _ := MatchResponseTarget(r, m, TargetsFor(m, targets)); !matched || tg.JobID != 7 {
				t.Errorf("not matched to the job: %+v", r)
			}
		})
	}
	// What a fix must keep: the quoted earlier mail below a reply is no news.
	for _, c := range []struct{ subj, text string }{
		{"RE: Application Electrician", "Thanks, noted.\n\n-----Original Message-----\n" + en},
		{"YNT: Başvurunuz", "Teşekkürler.\n\n-----Özgün İleti-----\n" + tr},
		{"Re: Application Electrician", "Thanks, noted.\n\nOn Mon, 5 Jan 2026 at 10:00, HR <jobs@betaklinik.com> wrote:\n> " + strings.ReplaceAll(en, "\n", "\n> ")},
	} {
		if r, ok := ClassifyResponse(Message{Subject: c.subj, Text: c.text, From: "ik@betaklinik.com"}); ok {
			t.Errorf("control: reply %q read as %s", c.subj, r.Kind)
		}
	}
}

// "Unfortunately your application for the Staff Nurse position was unsuccessful" is the
// plainest refusal there is; the name of the position is longer than the rule allows.
func TestBughuntR88BUnsuccessful(t *testing.T) {
	kind := func(s string) string {
		r, ok := ClassifyResponse(Message{Subject: "Your application", Text: "Dear Ayse,\n\n" + s + "\n\nKind regards", From: "hr@betaclinic.com"})
		if !ok {
			return "none"
		}
		return string(r.Kind)
	}
	for _, c := range []struct{ want, text string }{
		{"rejected", "Unfortunately, your application was unsuccessful."}, // controls
		{"rejected", "Unfortunately, your application for the Electrician position was unsuccessful."},
		{"rejected", "Unfortunately, your application for the Staff Nurse position at Beta Clinic has been unsuccessful."},
		{"rejected", "We regret to inform you that your application for the Staff Nurse position at Beta Clinic was unsuccessful."},
		{"rejected", "Unfortunately, your application for the Staff Nurse position was unsuccessful."},
		{"rejected", "Unfortunately, your application for the Electrician position at Beta Clinic was unsuccessful."},
		{"rejected", "I am sorry to tell you that your application for the role of Senior Staff Nurse was unsuccessful."},
		{"none", "We will let you know by Friday whether your application for the Staff Nurse position was unsuccessful."},
		{"none", "If your application for the Staff Nurse position at Beta Clinic was unsuccessful, you can ask for feedback."},
		{"received", "Thank you, we have received your application. If you have not heard from us within three weeks, please assume your application for the Staff Nurse position was unsuccessful."},
	} {
		if got := kind(c.text); got != c.want {
			t.Errorf("%s, want %s: %s", got, c.want, c.text)
		}
	}
}
