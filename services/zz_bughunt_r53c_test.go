// file: services/zz_bughunt_r53c_test.go
package services

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// r53Platform is a job site that records the phrases it was searched for.
type r53Platform struct {
	mu    sync.Mutex
	asked []string
	runs  int
}

func (p *r53Platform) ATS() model.ATS { return model.ATSISKUR }
func (p *r53Platform) Fetch(_ context.Context, _ sources.Doer, r sources.Request) (sources.Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.runs++
	p.asked = append(p.asked, r.Company.Queries...)
	return sources.Result{Jobs: []sources.RawJob{{SourceID: "1", URL: "https://example.com/1", Title: "Forklift Operatörü"}}}, nil
}

// The fetch at the first launch runs before there is a profile, so İŞKUR and
// Kariyer.net are asked for the newest postings of every profession. The run at
// the end of the wizard has the target roles and must search for them.
func TestR53FirstJobsSearchThePlatformsForTheTargetRoles(t *testing.T) {
	ctx := context.Background()
	start := func(withProfileFirst bool) *r53Platform {
		st := openWatchStore(t)
		if err := st.SyncCompanies(ctx, []model.Company{{Slug: "iskur", Name: "İŞKUR", ATS: model.ATSISKUR, Board: "feed"}}); err != nil {
			t.Fatal(err)
		}
		pf := &r53Platform{}
		src := NewSourceService(st, collect.New(st, sources.Registry{model.ATSISKUR: pf}, collect.Options{}), nil)
		pr := profile.New()
		src.Profile = func() (*profile.Profile, error) { return pr, nil }
		src.initPackSeeding(ctx)
		save := func() {
			p := profile.New()
			p.Preferences.TargetRoles = []string{"Hemşire"}
			p.Preferences.RoleCategories = []string{"healthcare"}
			pr = p
		}
		if withProfileFirst {
			save()
		}
		done, err := src.StartFullFetch(ctx) // at launch, behind the wizard
		if err != nil {
			t.Fatal(err)
		}
		<-done
		if pf.runs != 1 {
			t.Fatalf("control: %d fetches at launch", pf.runs)
		}
		save()
		ob := NewOnboardingService(src, nil)
		if err := ob.StartFirstJobs(0); err != nil {
			t.Fatal(err)
		}
		waitPhase(t, ob, "done")
		return pf
	}
	if pf := start(true); !slices.Contains(pf.asked, "Hemşire") {
		t.Fatalf("control: with the profile at launch, asked for %q", pf.asked)
	}
	if pf := start(false); !slices.Contains(pf.asked, "Hemşire") {
		t.Errorf("the wizard says done, İŞKUR was fetched %d time(s) and asked for %q, never for the target role", pf.runs, pf.asked)
	}
}

// No AI connection yet: the last step only collects. The user goes back, connects
// one and comes again while the collecting still runs. The jobs must be scored.
func TestR53FirstJobsScoresWhenTheProviderCameLater(t *testing.T) {
	// Control: with the provider from the start the same fetch ends in scoring.
	f := &fakeFirstJobs{fetching: make(chan struct{})}
	s := newTestOnboarding(f)
	_ = s.StartFirstJobs(10)
	f.set(func() { close(f.fetching); f.fetching = nil })
	waitPhase(t, s, "score")
	f.set(func() { f.scoring = false })
	waitPhase(t, s, "done")

	f = &fakeFirstJobs{fetching: make(chan struct{})}
	s = newTestOnboarding(f)
	_ = s.StartFirstJobs(0)
	if st := s.FirstJobs(); !st.Active {
		t.Fatalf("control: %+v", st)
	}
	if err := s.StartFirstJobs(10); err != nil { // accepted without an error
		t.Fatal(err)
	}
	f.set(func() { close(f.fetching); f.fetching = nil })
	for end := time.Now().Add(5 * time.Second); s.FirstJobs().Phase == "fetch" && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	if st := s.FirstJobs(); st.TopN != 10 || st.Phase != "score" {
		t.Errorf("run = %+v; the 10 jobs that were asked for are never scored", st)
	}
	s.CancelFirstJobs()
}
