package services

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// One mail tells the outcome of two positions, only one of which is tracked. The
// refusal of the other one must not reject the application that goes on.
func TestR72BMailWithTwoOutcomes(t *testing.T) {
	for _, c := range []struct {
		name, job, subject, body string
		not, want                model.UserState // want "" = only not is checked
	}{
		{"refused Cook, invited Nurse", "Nurse", "Your application at Acme",
			"Unfortunately, we will not be moving forward with your application for the Cook position. However, we would like to invite you to an interview for the Nurse position.", model.StateRejected, ""},
		{"one line each", "Nurse", "Your applications",
			"Nurse: we would like to invite you to an interview.\nCook: unfortunately, we will not be moving forward with your application.", model.StateRejected, ""},
		{"offer Nurse, refused Cook", "Nurse", "Your applications",
			"We are delighted to offer you the Nurse position at Acme. Unfortunately, your application for the Cook position was not successful.", model.StateRejected, ""},
		{"Turkish", "Hemşire", "Başvurunuz hakkında",
			"Acme bünyesindeki Hemşire pozisyonu için sizi mülakata davet etmek isteriz. Aşçı pozisyonu için başvurunuz ise olumsuz sonuçlanmıştır.", model.StateRejected, ""},
		{"control: the refused one is tracked", "Cook", "Your application at Acme",
			"Unfortunately, we will not be moving forward with your application for the Cook position. However, we would like to invite you to an interview for the Nurse position.", "", model.StateRejected},
		{"control: invited, other one filled", "Nurse", "Your applications",
			"The Cook position has been filled, but we would like to invite you to an interview for the Nurse role on Tuesday.", "", model.StateInterview},
		{"control: refused after the interview", "Nurse", "Your application",
			"We were happy to invite you to an interview for the Nurse position. Unfortunately, we will not be moving forward with your application.", "", model.StateRejected},
		{"control: both refused", "Nurse", "Your applications",
			"Unfortunately, we will not be moving forward with your application for the Cook position. Unfortunately, we will not be moving forward with your application for the Nurse position either.", "", model.StateRejected},
		{"control: only an invitation", "Nurse", "Your application",
			"We would like to invite you to an interview for the Nurse position on Tuesday.", "", model.StateInterview},
		{"control: only a refusal", "Nurse", "Your application",
			"Unfortunately, we will not be moving forward with your application for the Nurse position.", "", model.StateRejected},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, st, _ := newEmailService(t)
			id := serviceJob(t, st, "acme", "Acme", c.job, model.StateApplied)
			r35CScan(t, s, r35CMail("hr@acme.example", "Acme HR", "1", c.subject, "Hello,\n\n"+c.body))
			got := r35CState(t, st, id)
			if c.want != "" && got != c.want || c.not != "" && got == c.not {
				t.Errorf("%s is %q, want %q, not %q", c.job, got, c.want, c.not)
			}
		})
	}
}

const r72bPage = "https://www.linkedin.com/jobs/view/data-intern-at-initech-3999999999"

func r72bHTML() string {
	return "<html><body><h1>Data Intern</h1><p>" + strings.Repeat("We look for a data intern with SQL skills in Izmir. ", 20) + "</p></body></html>"
}

// The posting of an alert mail is already in the pool, under another source.
func TestR72BAlertOfAKnownPosting(t *testing.T) {
	collected := func(source model.ATS, id, url string) func(*testing.T, *EmailService) {
		return func(t *testing.T, s *EmailService) {
			j := model.Job{CanonicalKey: "ornek|asci|izmir", Source: source, SourceID: id, URL: url, ApplyURL: url, Title: "Aşçı", Company: "Örnek", CompanySlug: "ornek",
				Postings: []model.Posting{{Source: source, SourceID: id, URL: url, ApplyURL: url}}}
			if _, _, err := s.store.UpsertJobs(t.Context(), "2026-12-01T00:00:00Z", []model.Job{j}); err != nil {
				t.Fatal(err)
			}
		}
	}
	const kariyer = "https://www.kariyer.net/is-ilani/ornek-asci-3456789"
	for _, c := range []struct {
		name, mail string
		before     func(*testing.T, *EmailService)
		exists     bool
	}{
		{"sent by the extension", linkedinAlert, func(t *testing.T, s *EmailService) {
			if _, err := s.pipe.AddPage(t.Context(), r72bPage, r72bHTML()); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"collected from Kariyer.net", "Aşçı\nÖrnek\nİzmir\n" + kariyer + "\n", collected("kariyer", "3456789", kariyer), true},
		{"control: the same mail before", linkedinAlert, func(t *testing.T, s *EmailService) {
			pv, err := s.ParseText(t.Context(), linkedinAlert)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.AddCandidates(t.Context(), pv.Candidates); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"control: another posting", linkedinAlert, func(t *testing.T, s *EmailService) {
			if _, err := s.pipe.AddPage(t.Context(), strings.Replace(r72bPage, "3999999999", "3999999998", 1), r72bHTML()); err != nil {
				t.Fatal(err)
			}
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, st, _ := newEmailService(t)
			c.before(t, s)
			pv, err := s.ParseText(t.Context(), c.mail)
			if err != nil || len(pv.Candidates) != 1 {
				t.Fatalf("%+v %v", pv, err)
			}
			if pv.Candidates[0].Exists != c.exists {
				t.Errorf("exists = %v, want %v", pv.Candidates[0].Exists, c.exists)
			}
			if c.mail != linkedinAlert { // its page would be fetched
				return
			}
			if _, err := s.AddCandidates(t.Context(), pv.Candidates); err != nil {
				t.Fatal(err)
			}
			want, n := 2, 0
			if c.exists {
				want = 1
			}
			if err := st.DB().QueryRow(`SELECT COUNT(*) FROM jobs`).Scan(&n); err != nil || n != want {
				t.Errorf("%d jobs %v, want %d", n, err, want)
			}
		})
	}
}

// The kept job is known from an alert mail, the merged copy has the posting.
func TestR72BMergeIntoAnAlertJobKeepsThePosting(t *testing.T) {
	const full = "Our clinic looks for a data intern. You write SQL reports, clean records and present results every week."
	for _, c := range []struct {
		name string
		edit string // SQL on the kept job
		want string // part of the text after the merge
	}{
		{"alert mail", ``, full},
		{"control: no text at all", `UPDATE jobs SET description_text = '', description_html = '' WHERE id = ?`, full},
		{"control: a posting of its own", `UPDATE jobs SET source = 'manual', description_text = 'The own long text of the kept posting, with all its details.' WHERE id = ?`, "The own long text"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			s, st, _ := newEmailService(t)
			pv, err := s.ParseText(ctx, linkedinAlert)
			if err != nil {
				t.Fatal(err)
			}
			sum, err := s.AddCandidates(ctx, pv.Candidates)
			if err != nil || sum.Created != 1 {
				t.Fatalf("%+v %v", sum, err)
			}
			var kept int64
			if err := st.DB().QueryRow(`SELECT id FROM jobs`).Scan(&kept); err != nil {
				t.Fatal(err)
			}
			if c.edit != "" {
				if _, err := st.DB().Exec(c.edit, kept); err != nil {
					t.Fatal(err)
				}
			}
			before, err := st.GetJob(ctx, kept)
			if err != nil {
				t.Fatal(err)
			}
			dup := serviceJob(t, st, "initech", "Initech", "Data Intern", model.StateNew)
			if _, err := st.DB().Exec(`UPDATE jobs SET description_text = ? WHERE id = ?`, full, dup); err != nil {
				t.Fatal(err)
			}
			q := NewQualityService(st)
			if err := q.Merge(ctx, dup, kept); err != nil {
				t.Fatal(err)
			}
			if j, err := st.GetJob(ctx, kept); err != nil || !strings.Contains(j.DescriptionText, c.want) {
				t.Errorf("text after the merge: %q %v", j.DescriptionText, err)
			}
			if err := q.Unmerge(ctx, dup); err != nil {
				t.Fatal(err)
			}
			if j, err := st.GetJob(ctx, kept); err != nil || j.DescriptionText != before.DescriptionText {
				t.Errorf("text after the undo: %q %v", j.DescriptionText, err)
			}
		})
	}
}

// Notepad and PowerShell save "Unicode" text as UTF-16.
func TestR72BMailSavedAsUTF16(t *testing.T) {
	enc := func(o binary.AppendByteOrder) []byte {
		var b []byte
		for _, u := range utf16.Encode([]rune("\ufeff" + linkedinAlert)) {
			b = o.AppendUint16(b, u)
		}
		return b
	}
	for _, c := range []struct {
		name string
		raw  []byte
	}{
		{"UTF-16 LE", enc(binary.LittleEndian)},
		{"UTF-16 BE", enc(binary.BigEndian)},
		{"control: UTF-8", []byte(linkedinAlert)},
		{"control: UTF-8 with BOM", []byte("\ufeff" + linkedinAlert)},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, _, _ := newEmailService(t)
			pv, err := s.ParseFiles(t.Context(), []string{base64.StdEncoding.EncodeToString(c.raw)})
			if err != nil || len(pv.Candidates) != 1 || pv.Candidates[0].Title != "Data Intern" {
				t.Errorf("%+v %v, want the one job", pv, err)
			}
		})
	}
}
