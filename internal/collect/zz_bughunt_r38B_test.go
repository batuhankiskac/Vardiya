package collect

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The model of the pool: employers with their own boards, two job sites that
// show some of the same openings, and openings that are changed, renamed, moved,
// closed and published again. The generator knows the truth of each day.
type r38BOpening struct {
	n, emp      int
	title, city string
	version     int
	deadline    time.Time // zero: none stated
	inText      bool      // the deadline is only in the text
	open        bool
	ids         map[model.ATS]string // the posting on each source
	seen        bool                 // fetched with these ids
	job         int64                // the job the user applied to (0 = none)
	lastFeed    time.Time            // last day a job site showed it
	renamed     int                  // day of the last new title or city
}

var (
	r38BEmployers = []string{"Mavi Otel", "Globex", "Deniz Hastanesi", "Northwind"}
	r38BTitles    = []string{"Hemşire", "Aşçı", "Garson", "Nurse", "Truck Driver", "English Teacher", "Mechanical Engineer", "Kamyon Şoförü"}
	r38BCities    = []string{"İstanbul", "Ankara", "Berlin", "London", "Muğla", "Leeds"}
	r38BCountry   = map[string]string{"İstanbul": "TR", "Ankara": "TR", "Berlin": "DE", "London": "GB", "Muğla": "TR", "Leeds": "GB"}
)

func (o *r38BOpening) key() string { return fmt.Sprint(o.emp, "|", o.title, "|", o.city) }

func (o *r38BOpening) quote() string {
	return "Son başvuru tarihi: " + o.deadline.Format("02.01.2006")
}

func (o *r38BOpening) raw(src model.ATS) sources.RawJob {
	r := sources.RawJob{SourceID: o.ids[src], URL: "https://" + string(src) + ".example/" + o.ids[src], Title: o.title,
		LocationText: o.city, CityHint: o.city, CountryHint: r38BCountry[o.city]}
	text := fmt.Sprintf("<p>%s arıyoruz. İlan %d, sürüm %d.</p>", o.title, o.n, o.version)
	if !o.deadline.IsZero() {
		if o.inText {
			text += "<p>" + o.quote() + "</p>"
		} else {
			r.DeadlineAt = o.deadline.Format("2006-01-02") + "T00:00:00Z"
		}
	}
	r.DescriptionHTML = text
	if src != model.ATSGreenhouse {
		r.Company = r38BEmployers[o.emp]
	}
	return r
}

type r38BSource struct {
	ats  model.ATS
	jobs map[string][]sources.RawJob
}

func (s *r38BSource) ATS() model.ATS { return s.ats }

func (s *r38BSource) Fetch(_ context.Context, _ sources.Doer, req sources.Request) (sources.Result, error) {
	return sources.Result{Jobs: s.jobs[req.Company.Slug]}, nil
}

func TestBughuntR38BPool(t *testing.T) {
	runs := 20
	if v, err := strconv.Atoi(os.Getenv("R38B_RUNS")); err == nil {
		runs = v // more seeds by hand
	}
	sites := []model.ATS{model.ATSRemotive, model.ATSArbeitnow}
	for seed := 1; seed <= runs; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		ctx := context.Background()
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		var cos []model.Company
		for i, e := range r38BEmployers {
			cos = append(cos, model.Company{Slug: fmt.Sprintf("emp%d", i), Name: e, ATS: model.ATSGreenhouse, Board: "b"})
		}
		for _, s := range sites {
			cos = append(cos, model.Company{Slug: string(s), Name: string(s), ATS: s, Board: "feed"})
		}
		if err := st.SyncCompanies(ctx, cos); err != nil {
			t.Fatal(err)
		}
		now := time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC)
		src := &r38BSource{ats: model.ATSGreenhouse, jobs: map[string][]sources.RawJob{}}
		reg := sources.Registry{model.ATSGreenhouse: src}
		for _, s := range sites {
			reg[s] = &r38BSource{ats: s, jobs: src.jobs}
		}
		c := New(st, reg, Options{Client: bhDoer{}, Now: func() time.Time { return now }, Workers: 1})
		var all []*r38BOpening
		ids := 1000
		newIDs := func(o *r38BOpening) {
			o.ids, o.seen = map[model.ATS]string{}, false
			for _, s := range append([]model.ATS{model.ATSGreenhouse}, sites...) {
				ids++
				o.ids[s] = strconv.Itoa(ids)
			}
		}
		deadline := func(o *r38BOpening) {
			o.deadline, o.inText = time.Time{}, r.Intn(2) == 0
			if r.Intn(3) > 0 {
				o.deadline = now.Truncate(24*time.Hour).AddDate(0, 0, 5+r.Intn(40))
			}
		}
		// One employer has one opening of a title in a city, also over time.
		used := map[string]bool{}
		taken := func(o *r38BOpening) bool {
			was := used[o.key()]
			used[o.key()] = true
			return was
		}
		var log []string
		note := func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }
		for day := range 25 {
			for range 1 + r.Intn(4) {
				if len(all) < 12 && r.Intn(3) == 0 || len(all) == 0 {
					o := &r38BOpening{n: len(all), emp: r.Intn(len(r38BEmployers)), title: r38BTitles[r.Intn(len(r38BTitles))], city: r38BCities[r.Intn(len(r38BCities))], open: true}
					if taken(o) {
						continue
					}
					newIDs(o)
					deadline(o)
					all = append(all, o)
					note("day %d: new %d %s deadline %s text %v", day, o.n, o.key(), o.deadline.Format("01-02"), o.inText)
					continue
				}
				o := all[r.Intn(len(all))]
				if !o.open {
					if r.Intn(2) == 0 { // published again, as a new posting
						newIDs(o)
						o.version++
						deadline(o)
						o.open = true
						note("day %d: again %d %s deadline %s text %v", day, o.n, o.key(), o.deadline.Format("01-02"), o.inText)
					}
					continue
				}
				was := *o
				switch r.Intn(5) {
				case 0:
					o.open = false
					note("day %d: close %d", day, o.n)
				case 1:
					o.version++
					if deadline(o); o.deadline.IsZero() {
						o.deadline = was.deadline // a deadline a board no longer names stays known
					}
					o.inText = was.inText // where a board puts it does not change
					note("day %d: edit %d deadline %s text %v", day, o.n, o.deadline.Format("01-02"), o.inText)
				case 2:
					o.title = r38BTitles[r.Intn(len(r38BTitles))]
				case 3:
					o.city = r38BCities[r.Intn(len(r38BCities))]
				}
				if o.key() != was.key() {
					if taken(o) {
						o.title, o.city = was.title, was.city
					} else {
						if !o.seen || !o.lastFeed.IsZero() {
							o.job = 0 // a copy on a job site keeps the old job: nothing tells that it is out of date
						}
						o.renamed = day
						note("day %d: %d %s -> %s", day, o.n, was.key(), o.key())
					}
				}
			}
			for _, o := range all { // nobody keeps an opening online after its deadline
				if o.open && !o.deadline.IsZero() && o.deadline.AddDate(0, 0, 1).Before(now) {
					o.open = false
					note("day %d: over %d", day, o.n)
				}
			}
			var order []string
			for i := range r38BEmployers {
				slug := fmt.Sprintf("emp%d", i)
				order = append(order, slug)
				src.jobs[slug] = nil
				for _, o := range all {
					if o.open && o.emp == i {
						src.jobs[slug] = append(src.jobs[slug], o.raw(model.ATSGreenhouse))
					}
				}
			}
			for _, s := range sites {
				order = append(order, string(s))
				src.jobs[string(s)] = nil
				for _, o := range all {
					if o.open && r.Intn(3) == 0 {
						src.jobs[string(s)] = append(src.jobs[string(s)], o.raw(s))
						o.lastFeed = now
						if o.renamed == day {
							o.job = 0 // the copy may arrive first and is a job of its own
						}
					}
				}
			}
			r.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
			for _, slug := range order {
				p, err := c.FetchCompanies(ctx, slug)
				if err != nil || p.Failed > 0 {
					t.Fatal(err, p.LastError)
				}
				now = now.Add(time.Minute)
			}
			r38BCheck(t, st, all, now, func(o *r38BOpening, f string, a ...any) {
				var hist []string
				for _, l := range log {
					hist = append(hist, l)
				}
				t.Errorf("seed %d day %d opening %d %s: %s\n%s", seed, day, o.n, o.key(), fmt.Sprintf(f, a...), strings.Join(hist, "\n"))
			})
			if t.Failed() {
				return
			}
			// The AI reads what is new; the user applies to something.
			for _, o := range all {
				if !o.open {
					continue
				}
				o.seen = true
				id, ok, _ := st.JobIDBySource(ctx, string(model.ATSGreenhouse), o.ids[model.ATSGreenhouse])
				if !ok {
					t.Fatal("not stored")
				}
				j, _ := st.GetJob(ctx, id)
				if j.ExtractionStatus == model.ExtractionNone && r.Intn(2) == 0 {
					p := store.Patch{Summary: "s"}
					if o.inText && !o.deadline.IsZero() {
						p.DeadlineAt = model.FormatTime(model.EndOfDay(o.deadline))
						p.Evidence = []model.Evidence{{Field: "deadline", Quote: o.quote()}}
					}
					if err := st.ApplyExtraction(ctx, id, p, model.FormatTime(now)); err != nil {
						t.Fatal(err)
					}
				}
				if o.job == 0 && r.Intn(8) == 0 {
					o.job = id
					if err := st.SetUserState(ctx, id, model.StateApplied); err != nil {
						t.Fatal(err)
					}
				}
			}
			now = now.Add(time.Duration(24+r.Intn(96)) * time.Hour).Truncate(24 * time.Hour).Add(8 * time.Hour)
		}
		st.Close()
	}
}

func r38BCheck(t *testing.T, st *store.Store, all []*r38BOpening, now time.Time, bad func(o *r38BOpening, f string, a ...any)) {
	t.Helper()
	ctx := context.Background()
	open := map[int64]*r38BOpening{}
	for _, o := range all {
		id, ok, err := st.JobIDBySource(ctx, string(model.ATSGreenhouse), o.ids[model.ATSGreenhouse])
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			if o.open {
				bad(o, "not in the pool")
			}
			continue
		}
		j, err := st.GetJob(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if !o.open {
			if !j.Closed && now.Sub(o.lastFeed) > FeedExpiry+6*24*time.Hour {
				bad(o, "still open")
			}
			continue
		}
		if open[id] != nil {
			bad(o, "shares job %d with opening %d", id, open[id].n)
		}
		open[id] = o
		if j.Closed || j.Title != o.title || j.City != o.city || j.Country != r38BCountry[o.city] {
			bad(o, "stored as closed=%v %q in %q %s", j.Closed, j.Title, j.City, j.Country)
		}
		if !strings.Contains(j.DescriptionText, fmt.Sprintf("İlan %d, sürüm %d.", o.n, o.version)) {
			bad(o, "text %q", j.DescriptionText)
		}
		want := ""
		if !o.deadline.IsZero() {
			want = model.FormatTime(model.EndOfDay(o.deadline))
		}
		if j.DeadlineAt != want && !(o.inText && j.DeadlineAt == "") {
			bad(o, "deadline %q, want %q (in the text: %v) src %v", j.DeadlineAt, want, o.inText, j.FieldSrc)
		}
		if o.job != 0 && (id != o.job || j.UserState != model.StateApplied) {
			bad(o, "applied job %d, now %d %s", o.job, id, j.UserState)
		}
	}
	n := 0
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE closed = 0`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	l, err := st.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{})
	if err != nil || l.Total != n {
		t.Errorf("list %d, open %d %v", l.Total, n, err)
	}
}

// "Staff" is a level only in technical titles, and a "Yönetici Adayı" is no
// manager: these titles were hidden from beginners.
func TestBughuntR38BTitlesWithoutLevel(t *testing.T) {
	for title, want := range map[string]string{
		"Staff Nurse": "", "Staff Nurse - ICU": "", "Kitchen Staff": "", "Restaurant Staff": "", "Staff Accountant": "", "Warehouse Staff": "",
		"Yönetici Adayı": "", "Mağaza Müdür Adayı": "", "Mağaza Yönetici Adayı": "", "Lead Generation Specialist": "",
		"Staff Engineer": "senior", "Staff Software Engineer": "senior", "Senior Staff Engineer": "senior", "Staff Data Scientist": "senior", "Staff Product Designer": "senior",
		"Staff Site Reliability Engineer, Payments": "senior", "Senior Staff Nurse": "senior", "Junior Staff Nurse": "junior",
		"Mağaza Müdürü": "manager", "Satış Yöneticisi": "manager", "Lead Generation Manager": "manager", "Senior Lead Generation Specialist": "senior", "Lead Nurse": "lead", "Chief of Staff": "director",
	} {
		if got := ClassifySeniority(title, model.EmploymentUnknown); got != want {
			t.Errorf("%q: %q, want %q", title, got, want)
		}
	}
}

// Two postings of one opening: it is open until the later deadline.
func TestBughuntR38BLaterDeadline(t *testing.T) {
	a := model.Job{CanonicalKey: "k", DeadlineAt: "2026-12-01T20:59:59Z", Postings: []model.Posting{{Source: "lever", SourceID: "1"}}}
	b := model.Job{CanonicalKey: "k", DeadlineAt: "2027-01-15T20:59:59Z", Postings: []model.Posting{{Source: "lever", SourceID: "2"}}}
	for _, l := range [][]model.Job{{a, b}, {b, a}} {
		if got := Dedup(l); len(got) != 1 || got[0].DeadlineAt != b.DeadlineAt {
			t.Errorf("%d jobs, deadline %s", len(got), got[0].DeadlineAt)
		}
	}
}
