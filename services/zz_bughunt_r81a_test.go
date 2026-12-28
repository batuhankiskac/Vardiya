package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestR81ASearchAfterRename(t *testing.T) {
	for _, c := range []struct {
		name, second string
		gone         bool // the opening is off the board when the company is added again
	}{
		{"control: opening still online", "Clinic Ayla", false},
		{"control: same name, opening gone", "Klinik Aila", true},
		{"corrected name, opening gone", "Clinic Ayla", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			e := r79Setup(t, r79Post("1", "Nurse", "Berlin"), r79Post("2", "Cook", "Berlin"))
			fetch := func() {
				if _, err := e.col.FetchAll(ctx); err != nil {
					t.Fatal(err)
				}
			}
			slug, _ := e.s.AddCompany(ctx, "Klinik Aila", model.ATSGreenhouse, "acme", "")
			fetch()
			var id int64
			_ = e.st.DB().QueryRow(`SELECT id FROM jobs WHERE title = 'Nurse'`).Scan(&id)
			if err := e.st.SetUserState(ctx, id, model.StateApplied); err != nil {
				t.Fatal(err)
			}
			if c.gone {
				e.b.jobs = e.b.jobs[1:]
				fetch()
			}
			_ = e.s.RemoveCompany(ctx, slug)
			if _, err := e.s.AddCompany(ctx, c.second, model.ATSGreenhouse, "acme", ""); err != nil {
				t.Fatal(err)
			}
			fetch()
			j, _ := e.st.GetJob(ctx, id)
			l, err := e.st.ListJobs(ctx, model.JobFilter{Query: c.second + " nurse"}, model.Page{Limit: 50})
			if err != nil {
				t.Fatal(err)
			}
			if l.Total != 1 {
				t.Errorf("job of %q (closed %v): search for that name finds %d", j.Company, j.Closed, l.Total)
			}
		})
	}
}

func TestR81ANoteWhenBoardIsAddedAsAWhole(t *testing.T) {
	for _, own := range []string{"Binance", "", "Binance Global"} {
		t.Run("own name "+own, func(t *testing.T) {
			ctx := t.Context()
			e := r79Setup(t, r79Post("1", "Accountant", "Istanbul, Turkey"))
			in := &InsightsService{store: e.st}
			if _, err := e.col.FetchAll(ctx); err != nil {
				t.Fatal(err)
			}
			card, _ := in.CompanyCardForJob(ctx, 1)
			_ = in.SaveCompanyNotes(ctx, card.Slug, "Ask for Ms Kaya")
			_ = NewSourceService(e.st, e.col, nil).WatchCompany(ctx, card.Slug, card.Name)
			slug, err := e.s.AddCompany(ctx, own, model.ATSGreenhouse, "binance", "")
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range []string{"binance", slug} {
				if _, err := e.col.FetchCompanies(ctx, s); err != nil {
					t.Fatal(err)
				}
				card, _ = in.CompanyCardForJob(ctx, 1)
				w, _ := e.st.ListWatchedCompanies(ctx)
				t.Logf("after %s: %q note %q watch %+v", s, card.Name, card.Notes, w)
			}
			if card.Notes == "" {
				t.Errorf("no note on card %q", card.Name)
			}
		})
	}
}

func TestR81ATotalAfterRemoval(t *testing.T) {
	for _, c := range []struct {
		name        string
		listedFirst bool
		remove      bool
	}{
		{"control: both sources", false, false},
		{"control: listed source brought it first, own removed", true, true},
		{"own source brought it first, then removed", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			e := r79Setup(t, r79Post("1", "Accountant", "Istanbul, Turkey"), r79Post("2", "Lawyer", "Istanbul, Turkey"))
			slug, _ := e.s.AddCompany(ctx, "Binance", model.ATSGreenhouse, "binance", "")
			o := []string{slug, "binance"}
			if c.listedFirst {
				o = []string{"binance", slug}
			}
			for _, s := range o {
				if _, err := e.col.FetchCompanies(ctx, s); err != nil {
					t.Fatal(err)
				}
			}
			if c.remove {
				_ = e.s.RemoveCompany(ctx, slug)
			}
			l, _ := e.st.SourceStatuses(ctx)
			rows, total := 0, 0
			for _, r := range l {
				rows, total = max(rows, r.JobCount), total+r.OwnCount
			}
			if total != 2 || rows != 2 {
				t.Errorf("row says %d, total %d, want 2", rows, total)
			}
		})
	}
}

// Adding a board again gives the closed job the user applied to its new name.
func TestR81ARenameOfAClosedJob(t *testing.T) {
	for _, c := range []struct{ name, board, second, want string }{
		{"control: corrected name", "north-star", "Northstar Clinics", "Northstar Clinics"},
		{"control: same name", "north-star", "North Star Clinics", "North Star Clinics"},
		{"name left empty", "north-star", "", "North Star Clinics"},
		{"another board whose slug is written the same", "north.star", "Other GmbH", "North Star Clinics"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			e := r79Setup(t, r79Post("1", "Nurse", "Berlin"))
			slug, _ := e.s.AddCompany(ctx, "North Star Clinics", model.ATSGreenhouse, "north-star", "")
			if _, err := e.col.FetchAll(ctx); err != nil {
				t.Fatal(err)
			}
			if err := e.st.SetUserState(ctx, 1, model.StateApplied); err != nil {
				t.Fatal(err)
			}
			_ = e.st.SetCompanyNotes(ctx, "northstarclinics", "Ask for Ms Kaya")
			e.b.jobs = nil
			_, _ = e.col.FetchAll(ctx)
			_ = e.s.RemoveCompany(ctx, slug)
			if _, err := e.s.AddCompany(ctx, c.second, model.ATSGreenhouse, c.board, ""); err != nil {
				t.Fatal(err)
			}
			j, _ := e.st.GetJob(ctx, 1)
			n, _ := e.st.CompanyNotes(ctx, j.EmployerSlug)
			if !j.Closed || j.Company != c.want || n == "" {
				t.Errorf("closed %v, company %q (want %q), note %q", j.Closed, j.Company, c.want, n)
			}
		})
	}
}

func TestR81AAppreciate(t *testing.T) {
	const tr = "Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı. "
	const en = r75aNo + "Head Nurse position. "
	r73aMails(t, r74aMail{
		{"we would appreciate you accepting by Friday", "Nurse", en + "You are selected for an interview for the Nurse position and we would appreciate you accepting our invitation by Friday.", model.StateInterview},
		{"we would appreciate your accepting", "Nurse", en + "We would appreciate your accepting our invitation to an interview for the Nurse position by Friday.", model.StateInterview},
		{"kabul ettiğiniz ve ... bildirmeniz için", "Hemşire", tr + "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz ve uygun olduğunuz saati bildirmeniz için size bir bağlantı gönderdik.", model.StateInterview},
		{"kabul ettiğiniz ve ... seçmeniz için 2", "Hemşire", tr + "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz ve uygun olduğunuz saati seçmeniz için aşağıdaki bağlantıyı kullanın.", model.StateInterview},
		{"control: we appreciate you accepting", "Nurse", "We appreciate you accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"control: please accept", "Nurse", en + "Please accept our invitation to an interview for the Nurse position by Friday.", model.StateInterview},
		{"control: bildirin", "Hemşire", tr + "Hemşire pozisyonu için mülakat davetimizi kabul ettiğinizi cuma gününe kadar bildirmenizi rica ederiz.", model.StateInterview},
	})
}

// A note on "İŞKUR" was written for all its postings, not for the employer of one.
func TestR81ANoteOfAHiddenEmployer(t *testing.T) {
	for _, c := range []struct {
		name string
		src  model.ATS
		co   string
		want bool
	}{
		{"control: another spelling", model.ATSSecretCV, "Acme Clinics", true},
		{"source that hides the employer", model.ATSISKUR, "İŞKUR", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			st, _, in := r80Open(t)
			for i, src := range []model.ATS{model.ATSKariyer, c.src} {
				j := model.Job{CanonicalKey: string(src) + "|nurse", Source: src, SourceID: "1", URL: "https://example.org/" + string(src), Title: "Nurse", Company: []string{"Acme", c.co}[i],
					CompanySlug: string(src), City: "İstanbul", Country: "TR", DescriptionText: "We look for a nurse."}
				if _, _, err := st.UpsertJobs(ctx, "2026-12-20T10:00:00Z", []model.Job{j}); err != nil {
					t.Fatal(err)
				}
			}
			dup, _ := st.GetJob(ctx, 2)
			if err := st.SetCompanyNotes(ctx, dup.EmployerSlug, "older note"); err != nil {
				t.Fatal(err)
			}
			if err := st.MergeJobs(ctx, 2, 1, "2026-12-21T10:00:00Z"); err != nil {
				t.Fatal(err)
			}
			card, err := in.CompanyCardForJob(ctx, 1)
			if err != nil || (card.MergedNotes != "") != c.want {
				t.Errorf("card of %s: merged notes %q (key of the copy %s) %v", card.Name, card.MergedNotes, st.EmployerKey(ctx, dup), err)
			}
		})
	}
}
