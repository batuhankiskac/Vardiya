package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

const (
	r73aInvited = "We were happy to invite you to an interview for the Nurse position"
	r73aNo      = "nfortunately, we will not be moving forward with your application"
)

func r73aMails(t *testing.T, cases []struct {
	name, job, body string
	want            model.UserState
}) {
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, st, _ := newEmailService(t)
			id := serviceJob(t, st, "acme", "Acme", c.job, model.StateApplied)
			r35CScan(t, s, r35CMail("hr@acme.example", "Acme HR", "1", "Your application", "Hello,\n\n"+c.body))
			if got := r35CState(t, st, id); got != c.want {
				t.Errorf("%s is %q, want %q", c.job, got, c.want)
			}
		})
	}
}

// A refusal that looks back at the interview becomes an invitation when some words of the
// refusal are taken for the title of another position. Rejected at 979f7f0.
func TestR73ARefusalBecomesInvitation(t *testing.T) {
	r73aMails(t, []struct {
		name, job, body string
		want            model.UserState
	}{
		{"for employment with us", "Nurse", r73aInvited + ". Unfortunately, your application for employment with us was not successful.", model.StateRejected},
		{"for the job at Acme", "Nurse", r73aInvited + ". U" + r73aNo + " for the job at Acme Hospital.", model.StateRejected},
		{"label Decision", "Nurse", r73aInvited + ".\n\nDecision: u" + r73aNo + ".", model.StateRejected},
		{"label Status", "Nurse", r73aInvited + ".\nStatus: u" + r73aNo + ".", model.StateRejected},
		{"control: no title", "Nurse", r73aInvited + ". U" + r73aNo + ".", model.StateRejected},
		{"control: for this role", "Nurse", r73aInvited + ". U" + r73aNo + " for this role.", model.StateRejected},
		{"control: another position refused", "Nurse", "U" + r73aNo + " for the Cook position. However, we would like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"control: labels are positions", "Nurse", "Cook: u" + r73aNo + ".\nNurse: we would like to invite you to an interview.", model.StateInterview},
	})
}

// Left over from R72B-1: the refused title contains the one invited for, or both stand in
// one sentence. Also wrong at 979f7f0.
func TestR73ATwoOutcomesSimilarTitles(t *testing.T) {
	const invite = "we would like to invite you to an interview for the "
	r73aMails(t, []struct {
		name, job, body string
		want            model.UserState
	}{
		{"Head Nurse refused", "Nurse", "U" + r73aNo + " for the Head Nurse position. However, " + invite + "Nurse position.", model.StateInterview},
		{"Senior Data Analyst refused", "Data Analyst", "U" + r73aNo + " for the Senior Data Analyst position. However, " + invite + "Data Analyst position.", model.StateInterview},
		{"Nurse refused", "Nurse Manager", "U" + r73aNo + " for the Nurse position. However, " + invite + "Nurse Manager position.", model.StateInterview},
		{"one sentence", "Nurse", "U" + r73aNo + " for the Cook position, but " + invite + "Nurse position.", model.StateInterview},
		{"control: two sentences", "Nurse", "U" + r73aNo + " for the Cook position. However, " + invite + "Nurse position.", model.StateInterview},
		{"control: the tracked one refused", "Nurse", "U" + r73aNo + " for the Nurse position. However, " + invite + "Cook position.", model.StateRejected},
		{"control: refused in one sentence", "Nurse", "U" + r73aNo + " for the Nurse position, but " + invite + "Cook position.", model.StateRejected},
	})
}

// The posting of the alert is known only as a closed job, which the inbox does not show:
// the alert added a new job at 979f7f0, now it adds nothing.
func TestR73AAlertOfAClosedPosting(t *testing.T) {
	const kariyer = "https://www.kariyer.net/is-ilani/ornek-asci-3456789"
	for _, c := range []struct {
		name   string
		closed int
		exists bool
	}{{"closed", 1, false}, {"control: open", 0, true}} {
		t.Run(c.name, func(t *testing.T) {
			s, st, _ := newEmailService(t)
			j := model.Job{CanonicalKey: "ornek|asci|izmir", Source: "kariyer", SourceID: "3456789", URL: kariyer, ApplyURL: kariyer, Title: "Aşçı", Company: "Örnek", CompanySlug: "ornek",
				Postings: []model.Posting{{Source: "kariyer", SourceID: "3456789", URL: kariyer, ApplyURL: kariyer}}}
			if _, _, err := st.UpsertJobs(t.Context(), "2026-10-01T00:00:00Z", []model.Job{j}); err != nil {
				t.Fatal(err)
			}
			if _, err := st.DB().Exec(`UPDATE jobs SET closed = ?`, c.closed); err != nil {
				t.Fatal(err)
			}
			pv, err := s.ParseText(t.Context(), "Aşçı\nÖrnek\nİzmir\n"+kariyer+"\n")
			if err != nil || len(pv.Candidates) != 1 {
				t.Fatalf("%+v %v", pv, err)
			}
			if pv.Candidates[0].Exists != c.exists {
				t.Errorf("exists = %v, want %v", pv.Candidates[0].Exists, c.exists)
			}
		})
	}
}
