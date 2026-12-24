package services

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r35CMail(from, name, id, subject, text string) []byte {
	return fmt.Appendf(nil, "From: %s <%s>\nSubject: %s\nMessage-ID: <%s@example.com>\nContent-Type: text/plain; charset=utf-8\n\n%s\n", name, from, subject, id, text)
}

// r35CScan runs one check over the mails.
func r35CScan(t *testing.T, s *EmailService, mails ...[]byte) model.EmailResponseSummary {
	t.Helper()
	s.fetchResponses = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
		return emailimport.FetchResult{Messages: mails, State: emailimport.IMAPState{UIDValidity: 1, LastUID: 9}}, nil
	}
	if err := s.SaveIMAP(context.Background(), emailimport.IMAPConfig{Host: "imap.example.com", Username: "me"}, "pw", false); err != nil {
		t.Fatal(err)
	}
	sum, err := s.CheckResponses(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

func r35CState(t *testing.T, st *store.Store, id int64) model.UserState {
	t.Helper()
	j, err := st.GetJob(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return j.UserState
}

// A mail that names another job of the same employer does not move the one job
// that is still open: a rejection sent twice (applicant system and recruiter), or
// one for a job never marked as applied.
func TestBughuntR35COtherJobOfEmployer(t *testing.T) {
	const body = "Dear Dan,\n\nThank you for applying for the %s position at Globex. Unfortunately, we will not be moving forward with your application."
	for _, first := range []model.UserState{model.StateRejected, model.StateApplied, model.StateNew} {
		s, st, _ := newEmailService(t)
		nurse := serviceJob(t, st, "globex", "Globex", "Nurse", first)
		cook := serviceJob(t, st, "globex", "Globex", "Cook", model.StateApplied)
		r35CScan(t, s,
			r35CMail("no-reply@globex.com", "Globex Careers", "1", "Your application", fmt.Sprintf(body, "Nurse")),
			r35CMail("hr@globex.com", "Globex HR", "2", "Your application", fmt.Sprintf(body, "Nurse")))
		if got := r35CState(t, st, cook); got != model.StateApplied {
			t.Errorf("nurse %s: the cook job is %s", first, got)
		}
		want := first
		if first == model.StateApplied {
			want = model.StateRejected
		}
		if got := r35CState(t, st, nurse); got != want {
			t.Errorf("the nurse job is %s, want %s", got, want)
		}
	}
	// The open job is still found when the mail calls it otherwise, or by a part of its title.
	for _, c := range []struct{ title, other, named string }{
		{"Aşçı", "Garson", "Cook"},
		{"Staff Nurse", "Nurse Manager", "Nurse"},
		{"Nurse (Ankara)", "Cook", "Nurse"},
	} {
		s, st, _ := newEmailService(t)
		serviceJob(t, st, "globex", "Globex", c.other, model.StateNew)
		id := serviceJob(t, st, "globex", "Globex", c.title, model.StateApplied)
		r35CScan(t, s, r35CMail("hr@globex.com", "Globex HR", "1", "Your application", fmt.Sprintf(body, c.named)))
		if got := r35CState(t, st, id); got != model.StateRejected {
			t.Errorf("%s named %s: %s", c.title, c.named, got)
		}
	}
}

// A platform writes for all its employers: its address, link and slug do not say
// which job a mail is about.
func TestBughuntR35CMailOfPlatform(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		source           model.ATS
		slug, host, from string
	}{
		{model.ATSSecretCV, "secretcv", "www.secretcv.com", "bilgi@secretcv.com"},
		{model.ATSHimalayas, "himalayas", "himalayas.app", "hello@himalayas.app"},
		{"x-boards", "x-boards", "jobs.boards.example", "info@boards.example"},
		{model.ATSManual, "manual-initech", "www.eleman.net", "bilgi@eleman.net"},
	} {
		s, st, _ := newEmailService(t)
		if err := st.SyncCompanies(ctx, []model.Company{{Slug: c.slug, Name: "Board", ATS: c.source, Board: "feed", Website: "https://" + c.host}}); err != nil {
			t.Fatal(err)
		}
		u := "https://" + c.host + "/ilan/1"
		if _, err := st.ApplyFetch(ctx, c.slug, "2026-01-01T00:00:00Z", []model.Job{{CanonicalKey: "initech|kasiyer|", Source: c.source, SourceID: "1", URL: u,
			Title: "Kasiyer", Company: "Initech", CompanySlug: c.slug, Postings: []model.Posting{{Source: c.source, SourceID: "1", URL: u}}}}); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := st.DB().QueryRow(`SELECT id FROM jobs`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err := st.SetUserState(ctx, id, model.StateApplied); err != nil {
			t.Fatal(err)
		}
		mail := func(id, company string) []byte {
			return r35CMail(c.from, "Board", id, "Başvurunuz hakkında", "Merhaba,\n\n"+company+" firmasına yaptığınız başvurunuz olumsuz değerlendirilmiştir.")
		}
		r35CScan(t, s, mail("1", "Globex"))
		if got := r35CState(t, st, id); got != model.StateApplied {
			t.Errorf("%s: a rejection of another employer made the job %s", c.source, got)
		}
		r35CScan(t, s, mail("2", "Initech"))
		if got := r35CState(t, st, id); got != model.StateRejected {
			t.Errorf("%s: the employer's own rejection left the job %s", c.source, got)
		}
	}
}

// A full mailbox is read to its newest mail in one check, not 100 mails an hour.
func TestBughuntR35CFullMailbox(t *testing.T) {
	ctx := context.Background()
	s, st, _ := newEmailService(t)
	id := serviceJob(t, st, "globex", "Globex", "Cook", model.StateApplied)
	r35CScan(t, s)
	const parts = 9
	fail := 0
	s.fetchResponses = func(_ context.Context, _ emailimport.IMAPConfig, _ string, at emailimport.IMAPState) (emailimport.FetchResult, error) {
		n := at.LastUID + 1
		if fail > 0 && int(n)-10 == fail {
			return emailimport.FetchResult{}, errors.New("connection lost")
		}
		text := "See you on Friday."
		if n == 9+parts {
			text = "We are pleased to invite you to an interview on Monday."
		}
		return emailimport.FetchResult{Messages: [][]byte{r35CMail("hr@globex.com", "Globex HR", fmt.Sprint(n), "Hello", text)},
			State: emailimport.IMAPState{UIDValidity: 1, LastUID: n}, More: n < 9+parts}, nil
	}
	fail = 4 // what was read before the connection broke counts
	sum, err := s.CheckResponses(ctx)
	if err != nil || sum.Scanned != 4 || !sum.More {
		t.Fatalf("broken check: %+v %v", sum, err)
	}
	fail = 0
	if sum, err = s.CheckResponses(ctx); err != nil || sum.Scanned != parts-4 || sum.More || sum.Updated != 1 {
		t.Fatalf("%+v %v", sum, err)
	}
	if got := r35CState(t, st, id); got != model.StateInterview {
		t.Errorf("job is %s", got)
	}
}
