package services

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/apply"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestR82AThanksForAccepting(t *testing.T) {
	const tr = " Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı."
	const en = r75aNo + "Head Nurse position. "
	r73aMails(t, r74aMail{
		{"control: zaman ayırdığınız için", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz ve zaman ayırdığınız için teşekkür ederiz." + tr, model.StateRejected},
		{"control: ettiğiniz için", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz için teşekkür ederiz." + tr, model.StateRejected},
		{"ayırdığınız zaman için", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz ve ayırdığınız zaman için teşekkür ederiz." + tr, model.StateRejected},
		{"gösterdiğiniz ilgi için", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz ve gösterdiğiniz ilgi için teşekkür ederiz." + tr, model.StateRejected},
		{"ilginiz için", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz ve ilginiz için teşekkür ederiz." + tr, model.StateRejected},
		{"control: bildirmeniz için", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz ve uygun saati bildirmeniz için size bir bağlantı gönderdik." + tr, model.StateInterview},
		{"control: we would appreciate", "Nurse", en + "You are selected for an interview for the Nurse position and we would appreciate you accepting our invitation by Friday.", model.StateInterview},
		{"we would really appreciate", "Nurse", en + "You are selected for an interview for the Nurse position and we would really appreciate you accepting our invitation by Friday.", model.StateInterview},
		{"we would greatly appreciate", "Nurse", en + "We would greatly appreciate you accepting our invitation to an interview for the Nurse position by Friday.", model.StateInterview},
		{"control: we really appreciate", "Nurse", "We really appreciate you accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
	})
}

// A variant is deleted with its jobs; the next employer with the same first word gets the ID.
func TestR82APackageOfADeletedVariant(t *testing.T) {
	const old = "Cared for patients on the ward every night."
	bl := func(s string) []profile.Bullet { return []profile.Bullet{{Text: s}} }
	for _, c := range []struct {
		name, company  string
		variant, again bool
	}{
		{"control: no variant, entry deleted", "Özel İzmir Klinik", false, false},
		{"control: another first word", "Deniz Klinik", true, false},
		{"variant deleted", "Özel İzmir Klinik", true, false},
		{"variant deleted and made again under its name", "Özel İzmir Klinik", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			s, st, f, dir := newVariantProfileService(t)
			p := *profile.New()
			p.Basics.Name = "Ayşe Örnek"
			p.Experience = []profile.Experience{{Company: "Merkez Eczane", Role: "Assistant", Start: "2019-01", End: "2020-01", Bullets: bl("Sorted deliveries.")}}
			if r := s.Save(ctx, p); !r.OK {
				t.Fatalf("%+v", r)
			}
			if c.variant {
				if _, err := s.CreateVariant(ctx, "nurse"); err != nil {
					t.Fatal(err)
				}
			}
			d, _ := s.Get(ctx)
			n := *d.Profile
			n.Experience = append(n.Experience, profile.Experience{Company: "Özel Ankara Hastanesi", Role: "Nurse", Start: "2021-01", Bullets: bl(old)})
			if r := s.Save(ctx, n); !r.OK {
				t.Fatalf("%+v", r)
			}
			j := model.Job{CanonicalKey: "k", Source: model.ATSLever, SourceID: "1", URL: "https://example.org/1", Title: "Nurse", Company: "Acme", CompanySlug: "acme", DescriptionText: "Nurse for patients on the ward at night.",
				Postings: []model.Posting{{Source: model.ATSLever, SourceID: "1", URL: "https://example.org/1"}}}
			if _, err := st.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{j}); err != nil {
				t.Fatal(err)
			}
			e := &apply.Engine{Store: st, Profile: f.Load, Variant: f.ActiveName, DataDir: dir}
			v, err := e.GenerateLocal(ctx, 1, "en", "")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(v.BulletViews, func(b apply.BulletView) bool { return b.Text == old }) {
				t.Fatalf("no sentence: %+v", v.BulletViews)
			}
			if c.variant {
				if _, err := s.SetActiveVariant(ctx, "main"); err != nil {
					t.Fatal(err)
				}
				if err := s.DeleteVariant(ctx, "nurse"); err != nil {
					t.Fatal(err)
				}
				if c.again {
					if _, err := s.CreateVariant(ctx, "nurse"); err != nil {
						t.Fatal(err)
					}
				}
			} else {
				n.Experience = n.Experience[:1]
				if r := s.Save(ctx, n); !r.OK {
					t.Fatalf("%+v", r)
				}
			}
			d, _ = s.Get(ctx)
			n = *d.Profile
			n.Experience = append(n.Experience, profile.Experience{Company: c.company, Role: "Receptionist", Start: "2024-01", Bullets: bl("Answered the phone.")})
			if r := s.Save(ctx, n); !r.OK {
				t.Fatalf("%+v", r)
			}
			now, _ := f.Load()
			v, err = e.Get(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			for _, sec := range apply.BuildCV(now, v.Application).Sections {
				for _, en := range sec.Entries {
					if slices.Contains(en.Bullets, old) {
						t.Errorf("CV: %q at %q has %q (variant %q, stale %v, notices %q)", en.Title, en.Subtitle, old, v.ProfileVariant, v.Stale, v.Notices)
					}
				}
			}
		})
	}
}

// Removed and added again without a name: the note on the employer of an open job.
func TestR82ANoteAfterAddingAgainWithoutName(t *testing.T) {
	for _, c := range []struct{ name, second string }{{"control: same name", "North Star Clinics"}, {"control: new name", "Northstar Hospital"}, {"name left empty", ""}} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			e := r79Setup(t, r79Post("1", "Nurse", "Berlin"))
			slug, _ := e.s.AddCompany(ctx, "North Star Clinics", model.ATSGreenhouse, "nsc", "")
			_, _ = e.col.FetchAll(ctx)
			in := &InsightsService{store: e.st}
			card, _ := in.CompanyCardForJob(ctx, 1)
			_ = in.SaveCompanyNotes(ctx, card.Slug, "Ask for Ms Kaya")
			_ = e.s.RemoveCompany(ctx, slug)
			if _, err := e.s.AddCompany(ctx, c.second, model.ATSGreenhouse, "nsc", ""); err != nil {
				t.Fatal(err)
			}
			_, _ = e.col.FetchAll(ctx)
			card, _ = in.CompanyCardForJob(ctx, 1)
			if card.Notes == "" {
				t.Errorf("no note on card %q", card.Name)
			}
		})
	}
}

func TestR82ASourceListSpeed(t *testing.T) {
	ctx := t.Context()
	st, _, _ := r80Open(t)
	var cos []model.Company
	for i := range 300 {
		cos = append(cos, model.Company{Slug: fmt.Sprintf("c%d", i), Name: fmt.Sprintf("C%d", i), ATS: model.ATSGreenhouse, Board: fmt.Sprintf("b%d", i), Countries: []string{"TR"}})
	}
	if err := st.SyncCompanies(ctx, cos); err != nil {
		t.Fatal(err)
	}
	var js []model.Job
	for i := range 30000 {
		slug := fmt.Sprintf("c%d", i%300)
		if i%3 == 0 {
			slug = "gone"
		}
		js = append(js, model.Job{CanonicalKey: fmt.Sprint("k", i), Source: model.ATSGreenhouse, SourceID: fmt.Sprint(i), URL: "https://e.org", Title: "T", Company: "C", CompanySlug: slug})
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-20T10:00:00Z", js); err != nil {
		t.Fatal(err)
	}
	b := time.Now()
	if _, err := st.SourceStatuses(ctx); err != nil {
		t.Fatal(err)
	}
	d := time.Since(b)
	b = time.Now()
	if _, _, err := st.UpsertJobs(ctx, "2026-12-21T10:00:00Z", js); err != nil {
		t.Fatal(err)
	}
	t.Logf("list %v, update of 30000 %v", d, time.Since(b))
}

// A shared board removed and added again under another name while the listed source has the job too.
func TestR82ANoteOfASharedBoardAddedAgain(t *testing.T) {
	for _, c := range []struct {
		name, loc, second string
	}{
		{"control: same name", "Istanbul, Turkey", "Binance"},
		{"control: abroad, other name", "Paris, France", "Binance Global"},
		{"shared job, other name", "Istanbul, Turkey", "Binance Global"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			e := r79Setup(t, r79Post("1", "Accountant", c.loc))
			in := &InsightsService{store: e.st}
			slug, _ := e.s.AddCompany(ctx, "Binance", model.ATSGreenhouse, "binance", "")
			fetch := func() {
				for _, s := range []string{slug, "binance"} {
					if _, err := e.col.FetchCompanies(ctx, s); err != nil {
						t.Fatal(err)
					}
				}
			}
			fetch()
			card, _ := in.CompanyCardForJob(ctx, 1)
			_ = in.SaveCompanyNotes(ctx, card.Slug, "Ask for Ms Kaya")
			_ = e.s.WatchCompany(ctx, card.Slug, card.Name)
			_ = e.s.RemoveCompany(ctx, slug)
			if _, err := e.s.AddCompany(ctx, c.second, model.ATSGreenhouse, "binance", ""); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				fetch()
				card, _ = in.CompanyCardForJob(ctx, 1)
				if card.Notes == "" {
					w, _ := e.st.ListWatchedCompanies(ctx)
					t.Errorf("no note on card %q; watchlist %+v", card.Name, w)
				}
			}
		})
	}
}
