package services

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/programs"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type r79Env struct {
	st  *store.Store
	b   *r78Board
	col *collect.Collector
	s   *SourceService
}

func r79Setup(t *testing.T, jobs ...sources.RawJob) r79Env {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SyncCompanies(t.Context(), []model.Company{{Slug: "binance", Name: "Binance", ATS: model.ATSGreenhouse, Board: "binance", Countries: []string{"TR"}}}); err != nil {
		t.Fatal(err)
	}
	b := &r78Board{jobs}
	col := collect.New(st, sources.Registry{model.ATSGreenhouse: b}, collect.Options{})
	return r79Env{st, b, col, NewSourceService(st, col, nil)}
}

func r79Post(id, title, loc string) sources.RawJob {
	return sources.RawJob{SourceID: id, Title: title, LocationText: loc, URL: "https://boards.example/" + id, DescriptionHTML: "<p>Work.</p>"}
}

// From R78B-2: copies stored by the version before (keyed on the user's own slug). The user has
// seen the opening twice, hidden one and gone on with the other.
func TestR79AUserCopyFromBefore(t *testing.T) {
	for _, c := range []struct {
		name         string
		loc          string
		mine, listed model.UserState // "" = the listed source has no copy
	}{
		{"applied on the user's copy, the listed one hidden", "Istanbul, Turkey", model.StateApplied, model.StateHidden},
		{"applied on the user's copy, the listed one untouched", "Istanbul, Turkey", model.StateApplied, model.StateNew},
		{"control: applied on the listed copy, the user's one hidden", "Istanbul, Turkey", model.StateHidden, model.StateApplied},
		{"control: abroad, only the user's copy", "Paris, France", model.StateApplied, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			e := r79Setup(t, r79Post("1", "Accountant", c.loc))
			slug, err := e.s.AddCompany(ctx, "Binance", model.ATSGreenhouse, "binance", "")
			if err != nil {
				t.Fatal(err)
			}
			for _, co := range []model.Company{{Slug: "binance", Name: "Binance", ATS: model.ATSGreenhouse}, {Slug: slug, Name: "Binance", ATS: model.ATSGreenhouse}} {
				state := c.mine
				if co.Slug == "binance" {
					state = c.listed
				}
				if state == "" {
					continue
				}
				j := collect.Normalize(co, e.b.jobs[0]) // the key of the version before
				if _, err := e.st.ApplyFetch(ctx, co.Slug, "2026-12-20T08:00:00Z", []model.Job{j}); err != nil {
					t.Fatal(err)
				}
				var id int64
				if err := e.st.DB().QueryRow(`SELECT id FROM jobs WHERE canonical_key = ?`, j.CanonicalKey).Scan(&id); err != nil {
					t.Fatal(err)
				}
				if state != model.StateNew {
					if err := e.st.SetUserState(ctx, id, state); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := e.col.FetchAll(ctx); err != nil {
				t.Fatal(err)
			}
			var open int
			if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE closed = 0 AND user_state = 'applied'`).Scan(&open); err != nil {
				t.Fatal(err)
			}
			if open != 1 {
				rows, _ := e.st.DB().Query(`SELECT id || ' ' || canonical_key || ' ' || user_state || ' closed ' || closed FROM jobs`)
				defer rows.Close()
				var l []string
				for rows.Next() {
					var s string
					_ = rows.Scan(&s)
					l = append(l, s)
				}
				t.Errorf("the opening is online, but the job applied to is not open: %s", strings.Join(l, "; "))
			}
		})
	}
}

// From R78B-2: the number of open jobs of a source counts jobs.company_slug, and a shared job
// has only that of whoever brought it first.
func TestR79ASourceCounts(t *testing.T) {
	ctx := t.Context()
	e := r79Setup(t, r79Post("1", "Accountant", "Istanbul, Turkey"), r79Post("2", "Lawyer", "Istanbul, Turkey"), r79Post("3", "Cook", "Paris, France"))
	count := func(slug string) int {
		t.Helper()
		l, err := e.st.SourceStatuses(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range l {
			if r.Company.Slug == slug {
				return r.JobCount
			}
		}
		return -1
	}
	if _, err := e.col.FetchAll(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count("binance"); n != 2 {
		t.Errorf("control: listed source alone: %d open jobs, want 2", n)
	}
	slug, err := e.s.AddCompany(ctx, "Binance", model.ATSGreenhouse, "binance", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.col.FetchAll(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count("binance"); n != 2 {
		t.Errorf("control: listed source: %d open jobs, want 2", n)
	}
	if n := count(slug); n != 3 {
		t.Errorf("the whole board has 3 openings, its row says %d", n)
	}
}

// Off, on, removed, added again: the opening stays open while it is online.
func TestR79ASourceSwitches(t *testing.T) {
	ctx := t.Context()
	a, l := r79Post("1", "Accountant", "Istanbul, Turkey"), r79Post("2", "Lawyer", "Istanbul, Turkey")
	e := r79Setup(t, a, l)
	slug, _ := e.s.AddCompany(ctx, "Binance", model.ATSGreenhouse, "binance", "")
	open := func(step string, want int) {
		t.Helper()
		var n int
		_ = e.st.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE closed = 0`).Scan(&n)
		if n != want {
			t.Errorf("%s: %d open, want %d", step, n, want)
		}
	}
	all := func() { _, _ = e.col.FetchAll(ctx) }
	all()
	open("both", 2)
	_ = e.st.SetCompanyDisabled(ctx, slug, true)
	all()
	open("own off", 2)
	_, _ = e.col.FetchCompanies(ctx, slug)
	open("own fetched while off", 2)
	_ = e.st.SetCompanyDisabled(ctx, "binance", true)
	_ = e.st.SetCompanyDisabled(ctx, slug, false)
	_ = e.st.TouchCompany(ctx, slug, model.FormatTime(time.Now()))
	open("other way round, 304", 2)
	e.b.jobs = []sources.RawJob{a}
	all()
	open("one gone", 1)
	_ = e.st.SetCompanyDisabled(ctx, "binance", false)
	_ = e.s.RemoveCompany(ctx, slug)
	all()
	open("own removed", 1)
	_, _ = e.s.AddCompany(ctx, "Binance", model.ATSGreenhouse, "binance", "")
	e.b.jobs = []sources.RawJob{l}
	all()
	open("added again, the other posting", 1)
}

// From R78A-7: the calendar of a program that is tracked since three weeks after its page opened.
func TestR79ACalendarOfFollowingWindow(t *testing.T) {
	ctx, now := t.Context(), time.Now()
	day := func(n int) string { return now.AddDate(0, 0, n).Format(programs.DateLayout) }
	for _, c := range []struct {
		name  string
		first int // the day of the first look, which finds the page open
		want  bool
	}{
		{"first look 20 days after the opening", -40, true},
		{"control: first look 5 days after the opening", -55, true},
		{"control: seen to open yesterday", -1, false},
	} {
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		repo := &programs.Repo{DB: st.DB()}
		id, err := repo.Add(ctx, programs.Program{Key: "p", Company: "Globex", Name: "Yaz", Type: programs.TypeSummer, Source: programs.SourceUser}, now)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range []programs.Window{{Year: now.Year() - 1, Open: day(-60)}, {Year: now.Year(), Open: day(10), Close: day(40)}} {
			if err := repo.SetWindow(ctx, id, w); err != nil {
				t.Fatal(err)
			}
		}
		if err := repo.Track(ctx, id, 14, now); err != nil {
			t.Fatal(err)
		}
		if err := repo.RecordCheck(ctx, id, programs.StatusOpen, "", true, true, now.AddDate(0, 0, c.first)); err != nil {
			t.Fatal(err)
		}
		events, err := NewTrackerService(st).calendarEvents(ctx)
		if err != nil {
			t.Fatal(err)
		}
		got := false
		for _, e := range events {
			got = got || e.Start.Format(programs.DateLayout) == day(10)
		}
		if got != c.want {
			t.Errorf("%s: the stated opening is in the calendar: %v, want %v", c.name, got, c.want)
		}
	}
}

// From R78A-1: an invitation of today that speaks of accepting it, beside the refusal of a
// position with a similar title.
func TestR79AInvitationToAccept(t *testing.T) {
	const (
		en = r75aNo + "Head Nurse position. "
		tr = "Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı. "
	)
	r73aMails(t, r74aMail{
		{"confirm by accepting the calendar invitation", "Nurse", en + "Please select a time for your interview for the Nurse position by accepting the calendar invitation.", model.StateInterview},
		{"davetimizi kabul ettiğinizi bildirmenizi", "Hemşire", tr + "Hemşire pozisyonu için mülakat davetimizi kabul ettiğinizi cuma gününe kadar bildirmenizi rica ederiz.", model.StateInterview},
		{"davet edilen adaylar arasındasınız", "Hemşire", tr + "Hemşire pozisyonu için mülakata davet edilen adaylar arasındasınız.", model.StateInterview},
		{"control: select a time", "Nurse", en + "Please select a time for your interview for the Nurse position.", model.StateInterview},
		{"control: kabul edip etmediğinizi", "Hemşire", tr + "Hemşire pozisyonu için mülakat davetimizi kabul edip etmediğinizi cuma gününe kadar bildirmenizi rica ederiz.", model.StateInterview},
		{"control: kabul ettiğiniz için", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz için teşekkür ederiz. " + tr, model.StateRejected},
		{"control: accepting our invitation", "Nurse", "Thank you for accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"control: biriydiniz", "Hemşire", "Hemşire pozisyonu için mülakata davet edilen adaylardan biriydiniz. " + tr, model.StateRejected},
	})
}
