package services

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

func r80Rows(t *testing.T, e r79Env) string {
	t.Helper()
	rows, err := e.st.DB().Query(`SELECT id || ' ' || canonical_key || ' ' || user_state || ' closed ' || closed FROM jobs ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var l []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		l = append(l, s)
	}
	return strings.Join(l, "; ")
}

// r80Before stores one opening as the version before KeySlug did: a copy per source.
func r80Before(t *testing.T, e r79Env, slugs ...string) map[string]int64 {
	t.Helper()
	ids := map[string]int64{}
	for _, slug := range slugs {
		var js []model.Job
		for _, r := range e.b.jobs {
			js = append(js, collect.Normalize(model.Company{Slug: slug, Name: "Binance", ATS: model.ATSGreenhouse}, r))
		}
		if _, err := e.st.ApplyFetch(t.Context(), slug, "2026-12-20T08:00:00Z", js); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := e.st.DB().QueryRow(`SELECT id FROM jobs WHERE canonical_key = ?`, js[0].CanonicalKey).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[slug] = id
	}
	return ids
}

// From R79A-1: ApplyFetch ends the postings of a source that is off or removed only on the
// same job; copies that stay two are never the same job.
func TestR80ACopyOfASourceThatIsOff(t *testing.T) {
	for _, c := range []struct {
		name   string
		copies bool
		off    string // "listed", "own" or ""
	}{
		{"two copies, listed source off", true, "listed"},
		{"two copies, own source removed", true, "own"},
		{"control: two copies, both sources on", true, ""},
		{"control: one shared job, listed source off", false, "listed"},
		{"control: one shared job, own source removed", false, "own"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			e := r79Setup(t, r79Post("1", "Accountant", "Istanbul, Turkey"), r79Post("2", "Lawyer", "Istanbul, Turkey"))
			slug, err := e.s.AddCompany(ctx, "Binance", model.ATSGreenhouse, "binance", "")
			if err != nil {
				t.Fatal(err)
			}
			if c.copies {
				r80Before(t, e, "binance", slug)
			}
			if _, err := e.col.FetchAll(ctx); err != nil {
				t.Fatal(err)
			}
			switch c.off {
			case "listed":
				err = e.st.SetCompanyDisabled(ctx, "binance", true)
			case "own":
				err = e.s.RemoveCompany(ctx, slug)
			}
			if err != nil {
				t.Fatal(err)
			}
			e.b.jobs = e.b.jobs[1:] // the accountant is found
			if _, err := e.col.FetchAll(ctx); err != nil {
				t.Fatal(err)
			}
			var n int
			_ = e.st.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE closed = 0 AND title = 'Accountant'`).Scan(&n)
			if n != 0 {
				t.Errorf("the board, read by the other source, has no such opening any more, but %d copy is open: %s", n, r80Rows(t, e))
			}
		})
	}
}

// From R79A-1: copies are told apart by the posting id only. The same opening under a new id
// goes to the listed copy, and the one the user applied to closes.
func TestR80ACopyUnderANewID(t *testing.T) {
	for _, c := range []struct {
		name    string
		copies  bool
		applied string // on which copy
		next    []sources.RawJob
	}{
		{"published again under a new id", true, "own", []sources.RawJob{r79Post("9", "Accountant", "Istanbul, Turkey")}},
		{"a second posting of it, then the first one ends", true, "own", []sources.RawJob{r79Post("1", "Accountant", "Istanbul, Turkey"), r79Post("9", "Accountant", "Istanbul, Turkey")}},
		{"renamed", true, "own", []sources.RawJob{r79Post("1", "Senior Accountant", "Istanbul, Turkey")}},
		{"control: same id", true, "own", []sources.RawJob{r79Post("1", "Accountant", "Istanbul, Turkey")}},
		{"control: new id, applied on the listed copy", true, "binance", []sources.RawJob{r79Post("9", "Accountant", "Istanbul, Turkey")}},
		{"control: new id, only the user's copy", false, "own", []sources.RawJob{r79Post("9", "Accountant", "Istanbul, Turkey")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			e := r79Setup(t, r79Post("1", "Accountant", "Istanbul, Turkey"))
			slug, err := e.s.AddCompany(ctx, "Binance", model.ATSGreenhouse, "binance", "")
			if err != nil {
				t.Fatal(err)
			}
			from := []string{slug}
			if c.copies {
				from = append(from, "binance")
			} else if err := e.st.SetCompanyDisabled(ctx, "binance", true); err != nil {
				t.Fatal(err)
			}
			ids := r80Before(t, e, from...)
			id := ids[slug]
			if c.applied == "binance" {
				id = ids["binance"]
			}
			if err := e.st.SetUserState(ctx, id, model.StateApplied); err != nil {
				t.Fatal(err)
			}
			fetch := func() {
				if _, err := e.col.FetchAll(ctx); err != nil {
					t.Fatal(err)
				}
			}
			fetch()
			e.b.jobs = c.next
			fetch()
			if len(c.next) == 2 {
				e.b.jobs = c.next[1:]
				fetch()
			}
			j, err := e.st.GetJob(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if j.Closed {
				t.Errorf("the opening is online, but the job applied to is closed: %s", r80Rows(t, e))
			}
		})
	}
}

// A user's merge of the two copies, either way, survives fetches and follows the board.
func TestR80AMergedCopies(t *testing.T) {
	for _, keepOwn := range []bool{true, false} {
		t.Run(fmt.Sprint("keep own ", keepOwn), func(t *testing.T) {
			ctx := t.Context()
			e := r79Setup(t, r79Post("1", "Accountant", "Istanbul, Turkey"), r79Post("2", "Lawyer", "Istanbul, Turkey"))
			slug, _ := e.s.AddCompany(ctx, "Binance", model.ATSGreenhouse, "binance", "")
			ids := r80Before(t, e, "binance", slug)
			keep, dup := ids[slug], ids["binance"]
			if !keepOwn {
				keep, dup = dup, keep
			}
			if err := e.st.MergeJobs(ctx, dup, keep, model.FormatTime(time.Now())); err != nil {
				t.Fatal(err)
			}
			for i, title := range []string{"Accountant", "Senior Accountant", ""} {
				if title == "" {
					e.b.jobs = e.b.jobs[1:]
				} else {
					e.b.jobs[0].Title = title
				}
				if _, err := e.col.FetchAll(ctx); err != nil {
					t.Fatal(err)
				}
				j, _ := e.st.GetJob(ctx, keep)
				var merged int
				_ = e.st.DB().QueryRow(`SELECT COUNT(*) FROM job_merges WHERE job_id = ? AND into_id = ?`, dup, keep).Scan(&merged)
				if j.Closed != (title == "") || title != "" && j.Title != title || merged != 1 {
					t.Errorf("step %d: %q closed %v merged %d: %s", i, j.Title, j.Closed, merged, r80Rows(t, e))
				}
			}
		})
	}
}

func TestR80ASourceListSpeed(t *testing.T) {
	ctx := t.Context()
	e := r79Setup(t)
	var cos []model.Company
	for i := range 300 {
		co := model.Company{Slug: fmt.Sprintf("c%d", i), Name: fmt.Sprintf("C%d", i), ATS: model.ATSGreenhouse, Board: fmt.Sprintf("c%d", i)}
		if i%2 == 0 {
			co.Countries = []string{"TR"}
		}
		cos = append(cos, co)
	}
	if err := e.st.SyncCompanies(ctx, cos); err != nil {
		t.Fatal(err)
	}
	for _, co := range cos {
		var js []model.Job
		for k := range 34 {
			js = append(js, collect.Normalize(co, r79Post(fmt.Sprint(co.Slug, "-", k), fmt.Sprint("Job ", k), "Istanbul, Turkey")))
		}
		if _, err := e.st.ApplyFetch(ctx, co.Slug, "2026-12-20T08:00:00Z", js); err != nil {
			t.Fatal(err)
		}
	}
	from := time.Now()
	l, err := e.st.SourceStatuses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	d := time.Since(from)
	from = time.Now()
	_, _ = e.st.CopiesApart(ctx, model.ATSGreenhouse, "c1", "c2")
	t.Logf("%d sources in %v; CopiesApart %v; jobs %d", len(l), d, time.Since(from), l[0].JobCount)
	if d > 500*time.Millisecond {
		t.Errorf("source list takes %v", d)
	}
}
