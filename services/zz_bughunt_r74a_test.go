package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
)

type r74aMail = []struct {
	name, job, body string
	want            model.UserState
}

const (
	r74aPast = "We were happy to invite you to an interview for the "
	r74aNo   = "Unfortunately, we will not be moving forward with your application for the "
	r74aInv  = "We would like to invite you to an interview for the "
)

// The refusal names the tracked job by a shorter or longer title. Since R73A-1 only the
// exact title counts as the tracked one, so the refusal becomes an invitation.
func TestR74ARefusalWithAnotherFormOfTheTitle(t *testing.T) {
	r73aMails(t, r74aMail{
		{"longer title", "Nurse", r74aPast + "Nurse position. " + r74aNo + "Registered Nurse position.", model.StateRejected},                                   // right at cd432fe
		{"longer title, software", "Software Engineer", r74aPast + "Software Engineer role. " + r74aNo + "Senior Software Engineer role.", model.StateRejected}, // right at cd432fe
		{"shorter title", "Senior Nurse", r74aPast + "Senior Nurse position. " + r74aNo + "Nurse position.", model.StateRejected},
		{"Turkish: another suffix", "Satış Danışmanı", "Sizi Satış Danışmanı pozisyonu için mülakata davet ettik. Maalesef Satış Danışmanlığı pozisyonu için başvurunuz olumsuz sonuçlandı.", model.StateRejected},
		{"control: exact title", "Nurse", r74aPast + "Nurse position. " + r74aNo + "Nurse position.", model.StateRejected},
		{"control: title with a place", "Nurse (Leeds)", r74aPast + "Nurse position. " + r74aNo + "Nurse position.", model.StateRejected},
		{"control: another position refused, invited now", "Nurse", r74aNo + "Head Nurse position. However, we would like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"control: Turkish, another position refused", "Kasiyer", "Maalesef Aşçı pozisyonu için başvurunuz olumsuz sonuçlandı. Sizi Kasiyer pozisyonu için mülakata davet etmek istiyoruz.", model.StateInterview},
	})
}

// The refusal names the tracked job beside another one, or the tracked one is refused in a
// clause of its own.
func TestR74ARefusalOfBothPositions(t *testing.T) {
	r73aMails(t, r74aMail{
		{"one refusal, two positions", "Nurse", r74aNo + "Cook position and the Nurse position. " + r74aPast + "Nurse position last week.", model.StateRejected}, // right at cd432fe
		{"A or B position", "Nurse", r74aNo + "Cook or Nurse position. " + r74aPast + "Nurse position last week.", model.StateRejected},                          // right at cd432fe
		{"second refusal without a title", "Nurse", r74aNo + "Cook position. " + r74aPast + "Nurse position, but we chose another candidate.", model.StateRejected},
		{"control: second refusal recognised", "Nurse", r74aNo + "Cook position. " + r74aPast + "Nurse position as well, but your application was not successful.", model.StateRejected},
		{"control: only the other one refused", "Nurse", r74aNo + "Cook position. " + r74aInv + "Nurse position.", model.StateInterview},
	})
}

// A closed job the user has applied to is still in the tracker. An alert that shows its
// posting again offers it as a new job.
func TestR74AAlertOfAnAppliedClosedPosting(t *testing.T) {
	const posting = "https://www.linkedin.com/jobs/view/3456789012"
	for _, c := range []struct {
		name   string
		state  model.UserState
		closed int
		exists bool
	}{
		{"applied, then closed", model.StateApplied, 1, true},
		{"control: applied, open", model.StateApplied, 0, true},
		{"control: untouched, closed", model.StateNew, 1, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, st, _ := newEmailService(t)
			j := model.Job{CanonicalKey: "ornek|asci|izmir", Source: "manual", SourceID: "3456789012", URL: posting, ApplyURL: posting, Title: "Aşçı", Company: "Örnek", CompanySlug: "ornek",
				Postings: []model.Posting{{Source: "manual", SourceID: "3456789012", URL: posting, ApplyURL: posting}}}
			ids, _, err := st.UpsertJobs(t.Context(), "2026-10-01T00:00:00Z", []model.Job{j})
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetUserState(t.Context(), ids[0], c.state); err != nil {
				t.Fatal(err)
			}
			if _, err := st.DB().Exec(`UPDATE jobs SET closed = ?`, c.closed); err != nil {
				t.Fatal(err)
			}
			pv, err := s.ParseText(t.Context(), "Aşçı\nÖrnek\nİzmir\n"+posting+"\n")
			if err != nil || len(pv.Candidates) != 1 {
				t.Fatalf("%+v %v", pv, err)
			}
			res, err := s.AddCandidates(t.Context(), []emailimport.Candidate{pv.Candidates[0]})
			var n int
			_ = st.DB().QueryRow(`SELECT COUNT(*) FROM jobs`).Scan(&n)
			if err != nil {
				t.Fatal(err)
			}
			if (n == 1) != c.exists {
				t.Errorf("after adding it there are %d jobs (%+v)", n, res)
			}
			if pv.Candidates[0].Exists != c.exists {
				t.Errorf("exists = %v, want %v", pv.Candidates[0].Exists, c.exists)
			}
		})
	}
}
