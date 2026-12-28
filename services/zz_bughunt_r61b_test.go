package services

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/insights"
	"github.com/batuhankiskac/vardiya/internal/interview"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r61bAdd(t *testing.T, st *store.Store, feed model.Company, raw sources.RawJob) model.Job {
	t.Helper()
	ctx := context.Background()
	raw.URL = "https://example.com/" + feed.Slug + "/" + raw.SourceID
	ids, _, err := st.UpsertJobs(ctx, "2026-12-20T00:00:00Z", []model.Job{collect.Normalize(feed, raw)})
	if err != nil {
		t.Fatal(err)
	}
	j, err := st.GetJob(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func r61bProfile() *profile.Profile {
	p := profile.New()
	p.Experience = []profile.Experience{{Company: "Acme", Role: "Garson", Start: "2020", Bullets: []profile.Bullet{{Text: "Servis yaptım"}}}}
	profile.Normalize(p)
	return p
}

type r61bRunner struct{ prompt string }

func (r *r61bRunner) Run(_ context.Context, _ llm.Task, req llm.Request) (llm.Response, error) {
	r.prompt = req.User
	return llm.Response{}, context.Canceled
}

// ISKUR hides the employer: every posting carries the name "İŞKUR". The company
// card, its notes and the interview prompt then mix unrelated employers.
func TestR61BCardOfAHiddenEmployer(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name        string
		feed        model.Company
		first, next string // employers as the source writes them
		same        bool
	}{
		{"iskur", model.Company{Slug: "iskur", Name: "İŞKUR", ATS: model.ATSISKUR}, "İŞKUR", "İŞKUR", false},
		{"control: two employers of a feed", model.Company{Slug: "kariyer", Name: "Kariyer.net", ATS: model.ATSKariyer}, "Lokanta A", "Fabrika B", false},
		{"control: one employer of a feed", model.Company{Slug: "kariyer", Name: "Kariyer.net", ATS: model.ATSKariyer}, "Lokanta A", "Lokanta A", true},
	} {
		st := openWatchStore(t)
		p := r61bProfile()
		run := &r61bRunner{}
		load := func() (*profile.Profile, error) { return p, nil }
		s := NewInsightsService(&insights.Engine{Store: st, Profile: load}, &interview.Engine{Store: st, Profile: load, LLM: run}, st)
		a := r61bAdd(t, st, c.feed, sources.RawJob{SourceID: "1", Title: "Garson", Company: c.first, LocationText: "İzmir"})
		b := r61bAdd(t, st, c.feed, sources.RawJob{SourceID: "2", Title: "Kaynakçı", Company: c.next, LocationText: "Bursa"})
		card, err := s.CompanyCardForJob(ctx, a.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.SaveCompanyNotes(ctx, card.Slug, "Sahibi Ayşe Hanım, maaşı geç ödüyor"); err != nil {
			t.Fatal(err)
		}
		other, err := s.CompanyCardForJob(ctx, b.ID)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = s.GenerateInterview(ctx, b.ID, false, "tr")
		if run.prompt == "" {
			t.Fatal("no prompt")
		}
		if got := len(other.Jobs) == 2; got != c.same {
			t.Errorf("%s: the card of the second job lists %d jobs as those of one company", c.name, len(other.Jobs))
		}
		if got := other.Notes != ""; got != c.same {
			t.Errorf("%s: note of the first employer on the card of the second: %q", c.name, other.Notes)
		}
		if got := strings.Contains(run.prompt, "Ayşe Hanım"); got != c.same {
			t.Errorf("%s: note of the first employer in the interview prompt of the second: %v", c.name, got)
		}
	}
}

// The country field takes two letters: "Turkey" becomes "TU", no country at all,
// and every remote job open to people in Turkey only is excluded.
func TestR61BCountryThatIsNoCode(t *testing.T) {
	job := model.Job{Title: "Müşteri Temsilcisi", Remote: model.RemoteRemote, LocationText: "Remote, Turkey", Country: "TR"}
	for _, c := range []struct {
		country string
		ok      bool // a code: judged as before
		out     bool
	}{
		{"", true, false}, {"TR", true, false}, {"DE", true, true}, {"UK", true, true},
		{"TU", false, false}, {"XX", false, false},
	} {
		p := r61bProfile()
		p.Basics.Name = "Ayşe"
		p.Basics.Country = c.country
		p.Preferences.Cities, p.Preferences.RemoteOK = []string{"İstanbul"}, true
		told := false
		for _, i := range profile.Validate(p) {
			told = told || strings.HasPrefix(i.Path, "basics.country")
		}
		out := false
		for _, f := range match.HardFilters(p, job, time.Now()).Failed {
			out = out || strings.Contains(strings.ToLower(f.Filter), "loc")
		}
		if out != c.out && !(!c.ok && told) {
			t.Errorf("country %q: remote job in Turkey excluded=%v, told=%v", c.country, out, told)
		}
		if c.ok && told {
			t.Errorf("country %q refused", c.country)
		}
	}
}

// A licence got in 2025-06 that runs out "2025" was refused as ending before it began.
func TestR61BLicenceDatesOfDifferentPrecision(t *testing.T) {
	for _, c := range []struct {
		date, expires string
		bad           bool
	}{
		{"2025-06", "2025", false},
		{"2025", "2025-06", false}, {"2025-06", "2030", false}, {"2025-06", "2025-05", true}, {"2025-06", "2024", true},
	} {
		p := r61bProfile()
		p.Licences = []profile.Licence{{Name: "Forklift", Date: c.date, Expires: c.expires}}
		profile.Normalize(p)
		if got := profile.HasErrors(profile.Validate(p)); got != c.bad {
			t.Errorf("licence %s to %s refused: %v, want %v", c.date, c.expires, got, c.bad)
		}
		// Control: the same dates of a job.
		p.Licences = nil
		p.Experience[0].Start, p.Experience[0].End = c.date, c.expires
		if got := profile.HasErrors(profile.Validate(p)); got != c.bad {
			t.Errorf("control, job %s to %s refused: %v", c.date, c.expires, got)
		}
	}
}

// A posting for two cities passes the hard filter for either, but "Jobs that fit
// my preferences" of salaries and skills knows only the first.
func TestR61BSalaryScopeKnowsEveryPlaceOfAPosting(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		loc  string
		want int
	}{
		{"Ankara / İstanbul", 1}, {"İstanbul / Ankara", 1}, {"İstanbul", 1}, {"Ankara", 0},
	} {
		st := openWatchStore(t)
		p := r61bProfile()
		p.Preferences.Cities = []string{"İstanbul"}
		j := r61bAdd(t, st, model.Company{Slug: "kariyer", Name: "Kariyer.net", ATS: model.ATSKariyer},
			sources.RawJob{SourceID: "1", Title: "Garson", Company: "Lokanta", LocationText: c.loc, SalaryText: "40.000 TL"})
		fits := 1
		for range match.HardFilters(p, j, time.Now()).Failed {
			fits = 0
		}
		if fits != c.want {
			t.Fatalf("%s: the hard filter says %d (city %q)", c.loc, fits, j.City)
		}
		e := &insights.Engine{Store: st, Profile: func() (*profile.Profile, error) { return p, nil }}
		rep, err := e.Salary(ctx, insights.ScopePrefs, 0)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Jobs != c.want {
			b, _ := json.Marshal(rep.ByRole)
			t.Errorf("%s (stored city %q): %d jobs in the salary report, the matching finds %d: %s", c.loc, j.City, rep.Jobs, c.want, b)
		}
	}
}

// Clearing the text of a bullet deleted it with its tools and evidence, told as "Saved".
func TestR61BClearedBulletText(t *testing.T) {
	p := r61bProfile()
	p.Experience[0].Bullets = []profile.Bullet{
		{ID: "exp.acme.b1", Text: "", Tech: []string{"Logo Tiger", "SAP"}, Evidence: "günde 40 masa"},
		{Text: "", Tech: nil}, // control: an empty row goes
	}
	profile.Normalize(p)
	if n := len(p.Experience[0].Bullets); n != 1 && !profile.HasErrors(profile.Validate(p)) {
		t.Errorf("%d bullets left and nothing told", n)
	}
}
