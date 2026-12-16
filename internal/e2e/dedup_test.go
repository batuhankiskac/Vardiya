package e2e

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

const psTitle = "Product Specialist (New Grad)"

func (w *world) advance(d time.Duration) {
	w.clockMu.Lock()
	w.clock = w.clock.Add(d)
	w.clockMu.Unlock()
}

func (w *world) postings(title string) (all, active int) {
	j := w.jobByTitle(title)
	for _, p := range j.Postings {
		if p.Active {
			active++
		}
	}
	return len(j.Postings), active
}

// The same posting on Lever and on the Remotive feed is one job whatever the
// fetch order; it closes only when every posting is gone.
func TestCrossSourceDedupAndClosing(t *testing.T) {
	for _, order := range [][]string{{"dream-games", "remotive"}, {"remotive", "dream-games"}} {
		t.Run(order[0]+" first", func(t *testing.T) {
			w := newWorld(t)
			w.site.set(&w.site.remotive, remotiveJSON)
			for _, slug := range order {
				if _, err := w.coll.FetchCompanies(ctx, slug); err != nil {
					t.Fatal(err)
				}
			}
			if n := countTitle(w.list(model.JobFilter{}), psTitle); n != 1 {
				t.Fatalf("rows for the merged job: %d", n)
			}
			if all, active := w.postings(psTitle); all != 2 || active != 2 {
				t.Fatalf("postings %d/%d", active, all)
			}
			// Lever drops it; Remotive still lists it: open.
			w.site.set(&w.site.lever, "[]")
			w.coll.FetchCompanies(ctx, "dream-games")
			if j := w.jobByTitle(psTitle); j.Closed {
				t.Fatal("closed while still listed on Remotive")
			}
			// Remotive stops listing it; a feed only closes after 30 days of absence.
			w.site.set(&w.site.remotive, `{"jobs":[]}`)
			w.coll.FetchCompanies(ctx, "remotive")
			if j := w.jobByTitle(psTitle); j.Closed {
				t.Fatal("a feed must not close a job on one absent listing")
			}
			w.advance(31 * 24 * time.Hour)
			w.coll.FetchCompanies(ctx, "remotive")
			if j := w.jobByTitle(psTitle); !j.Closed {
				all, active := w.postings(psTitle)
				t.Fatalf("job with no active posting stayed open (company_slug=%s postings %d/%d)", j.CompanySlug, active, all)
			}
			// It comes back on Lever: reopened, URLs kept.
			w.site.set(&w.site.lever, string(testdata(t, "lever_dreamgames.json")))
			w.coll.FetchCompanies(ctx, "dream-games")
			if j := w.jobByTitle(psTitle); j.Closed {
				t.Fatal("a re-listed job must reopen")
			}
			if all, _ := w.postings(psTitle); all != 2 {
				t.Errorf("postings lost: %d", all)
			}
		})
	}
}

// Real companies.yaml slugs are the lower-case name without spaces
// ("dreamgames"), while an aggregator reports the employer as "Dream Games".
// Both must produce the same canonical key, otherwise the same posting shows
// up twice in the inbox.
func TestCrossSourceDedupWithRealSlugs(t *testing.T) {
	w := newWorld(t)
	if err := w.st.SyncCompanies(ctx, []model.Company{
		{Slug: "dreamgames", Name: "Dream Games", ATS: model.ATSLever, Board: "dreamgames"},
		{Slug: "remotive", Name: "Remotive", ATS: model.ATSRemotive, Board: "feed"}}); err != nil {
		t.Fatal(err)
	}
	w.site.set(&w.site.remotive, remotiveJSON)
	for _, slug := range []string{"dreamgames", "remotive"} {
		if _, err := w.coll.FetchCompanies(ctx, slug); err != nil {
			t.Fatal(err)
		}
	}
	if n := countTitle(w.list(model.JobFilter{}), psTitle); n != 1 {
		t.Errorf("the same job appears %d times", n)
	}
}
