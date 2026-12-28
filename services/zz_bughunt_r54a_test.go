// file: services/zz_bughunt_r54a_test.go
package services

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// r54Board answers per board; the board "slow" waits for gate.
type r54Board struct {
	mu      sync.Mutex
	fetched []string
	entered chan struct{}
	gate    chan struct{}
}

func (b *r54Board) ATS() model.ATS { return model.ATSLever }
func (b *r54Board) Fetch(_ context.Context, _ sources.Doer, r sources.Request) (sources.Result, error) {
	if r.Company.Board == "slow" {
		close(b.entered)
		<-b.gate
	}
	b.mu.Lock()
	b.fetched = append(b.fetched, r.Company.Board)
	b.mu.Unlock()
	return sources.Result{}, nil
}

// Two companies are added while a run is active; the first (a wrong board) is
// removed again. The other one must still be fetched.
func TestR54ARemovedCompanyDropsTheOthersThatWait(t *testing.T) {
	for _, remove := range []bool{false, true} { // false: control
		ctx := context.Background()
		st := openWatchStore(t)
		if err := st.SyncCompanies(ctx, []model.Company{{Slug: "slow", Name: "Slow", ATS: model.ATSLever, Board: "slow"}}); err != nil {
			t.Fatal(err)
		}
		b := &r54Board{entered: make(chan struct{}), gate: make(chan struct{})}
		src := NewSourceService(st, collect.New(st, sources.Registry{model.ATSLever: b}, collect.Options{}), nil)
		done, err := src.StartFullFetch(ctx)
		if err != nil {
			t.Fatal(err)
		}
		<-b.entered
		for _, name := range []string{"wrong", "right"} {
			if err := st.AddUserCompany(ctx, model.Company{Slug: "u-" + name, Name: name, ATS: model.ATSLever, Board: name}); err != nil {
				t.Fatal(err)
			}
			if err := src.FetchCompany("u-" + name); err != nil {
				t.Fatal(err)
			}
		}
		if remove {
			if err := src.RemoveCompany(ctx, "u-wrong"); err != nil {
				t.Fatal(err)
			}
		}
		close(b.gate)
		<-done
		if !slices.Contains(b.fetched, "right") {
			t.Errorf("removed=%v: fetched %q, the other added company never was", remove, b.fetched)
		}
	}
}

// r54Site is a job site; the search for a phrase fails the first time (offline)
// or is stopped by the user.
type r54Site struct {
	mu       sync.Mutex
	mode     string // "", "error", "cancel"
	searched int    // completed searches for a phrase
	started  chan struct{}
	once     sync.Once
}

func (p *r54Site) ATS() model.ATS { return model.ATSISKUR }
func (p *r54Site) Fetch(ctx context.Context, _ sources.Doer, r sources.Request) (sources.Result, error) {
	if len(r.Company.Queries) > 0 {
		fail := ""
		p.once.Do(func() { fail = p.mode })
		switch fail {
		case "error":
			return sources.Result{}, errors.New("no such host")
		case "cancel":
			close(p.started)
			<-ctx.Done()
			return sources.Result{}, ctx.Err()
		}
		p.mu.Lock()
		p.searched++
		p.mu.Unlock()
	}
	return sources.Result{Jobs: []sources.RawJob{{SourceID: "1", URL: "https://example.com/1", Title: "Forklift Operatörü"}}}, nil
}

// The search for the target roles was stopped or failed; the user starts the step
// again: it must search then.
func TestR54AFailedProfileSearchIsNotRepeated(t *testing.T) {
	for _, mode := range []string{"", "error", "cancel"} { // "": control
		ctx := context.Background()
		st := openWatchStore(t)
		if err := st.SyncCompanies(ctx, []model.Company{{Slug: "iskur", Name: "İŞKUR", ATS: model.ATSISKUR, Board: "feed"}}); err != nil {
			t.Fatal(err)
		}
		site := &r54Site{mode: mode, started: make(chan struct{})}
		src := NewSourceService(st, collect.New(st, sources.Registry{model.ATSISKUR: site}, collect.Options{}), nil)
		pr := profile.New()
		src.Profile = func() (*profile.Profile, error) { return pr, nil }
		src.initPackSeeding(ctx)
		done, err := src.StartFullFetch(ctx) // at launch, behind the wizard
		if err != nil {
			t.Fatal(err)
		}
		<-done
		p := profile.New()
		p.Preferences.TargetRoles = []string{"Hemşire"}
		pr = p
		ob := NewOnboardingService(src, nil)
		idle := func() {
			for end := time.Now().Add(5 * time.Second); ob.FirstJobs().Active || src.activeFetch() != nil; time.Sleep(time.Millisecond) {
				if time.Now().After(end) {
					t.Fatalf("still active: %+v", ob.FirstJobs())
				}
			}
		}
		_ = ob.StartFirstJobs(0)
		if mode == "cancel" {
			<-site.started
			ob.CancelFirstJobs()
		}
		idle()
		_ = ob.StartFirstJobs(0) // "try again"
		idle()
		if site.searched == 0 {
			t.Errorf("mode %q: second run ended with %q, İŞKUR was never searched for the target role", mode, ob.FirstJobs().Phase)
		}
	}
}
