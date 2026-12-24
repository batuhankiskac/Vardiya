package autopilot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// r39Prov answers extraction and scoring; err is what it does instead. It
// counts the answered calls per posting.
type r39Prov struct {
	fakeProv
	err   error
	after func() // runs once after the next answer (the app is closed, Stop is pressed)
	paid  map[string]int
	perID map[string]int
}

func (p *r39Prov) Complete(c context.Context, r llm.Request) (llm.Response, error) {
	if p.err != nil {
		return llm.Response{}, p.err
	}
	if err := c.Err(); err != nil {
		return llm.Response{}, err
	}
	i := strings.Index(r.User, "Posting-")
	id, _, _ := strings.Cut(r.User[i:], " ")
	kind := ClassRerank
	if r.SchemaName == "job_extraction" {
		kind = ClassExtract
	}
	p.paid[kind]++
	p.perID[kind+" "+id]++
	if f := p.after; f != nil {
		p.after = nil
		defer f()
	}
	if kind == ClassExtract {
		return llm.Response{Text: `{"employment_type":"internship","remote":"unknown","city":null,"country":null,"deadline":null,"language":"en","role_category":"software","seniority":"unknown","skills_required":["Go"],"skills_nice":[],"requirements":{"class_years":null,"gpa_min":null,"graduation_window":null,"languages":[],"other":[]},"summary_tr":"Go stajı.","salary_text":null,"evidence":[]}`, Provider: "fake", Model: "m"}, nil
	}
	return p.fakeProv.Complete(c, r)
}

type r39Board struct {
	answer func(slug string) (sources.Result, error)
}

func (b r39Board) ATS() model.ATS { return model.ATSGreenhouse }
func (b r39Board) Fetch(_ context.Context, _ sources.Doer, r sources.Request) (sources.Result, error) {
	return b.answer(r.Company.Slug)
}

type r39Opening struct {
	name    string
	fits    bool
	on, off time.Time // online from, until
	seen    time.Time // first fetched
	touched bool      // the user keeps it hidden or saved
	hidden  bool      // hidden by mistake for the moment
	known   bool      // the user has had it in hand
	seenOff bool      // first fetched while the autopilot was off
}

// Weeks with the autopilot: boards fail, answer nothing or with a part, the
// provider is down or over quota, the computer sleeps, the app is closed in
// the middle, the user hides a job and takes it back. Every fitting opening
// that stayed online is announced once, no posting is paid for twice, the
// daily limits hold and nothing is spent while it is switched off.
func TestBughuntR39CAutopilotWeeks(t *testing.T) {
	runs := 3
	if v, err := strconv.Atoi(os.Getenv("R39C_RUNS")); err == nil {
		runs = v
	}
	zone := Zone
	defer func() { Zone = zone }()
	for seed := 1; seed <= runs && !t.Failed(); seed++ {
		r39Weeks(t, int64(seed))
	}
}

func r39Weeks(t *testing.T, seed int64) {
	r := rand.New(rand.NewSource(seed))
	Zone = time.FixedZone("TRT", 3*3600)
	e := newEnv(t)
	prov := &r39Prov{paid: map[string]int{}, perID: map[string]int{}}
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	mgr.Sleep = func(context.Context, time.Duration) error { return nil }
	mgr.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return prov, nil }
	e.eng.LLM = mgr
	pipe := pipeline.New(e.st, mgr)
	pipe.Now = e.now
	e.run.Extract = pipe

	var log []string
	note := func(f string, a ...any) { log = append(log, e.clock.Format("01-02 15:04 ")+fmt.Sprintf(f, a...)) }
	bad := func(f string, a ...any) {
		t.Errorf("seed %d %s: %s\n%s", seed, e.clock.Format("01-02 15:04"), fmt.Sprintf(f, a...), strings.Join(log, "\n"))
	}

	const boards = 3
	var cos []model.Company
	for i := range boards {
		cos = append(cos, model.Company{Slug: fmt.Sprintf("emp%d", i), Name: fmt.Sprintf("Emp%d", i), ATS: model.ATSGreenhouse, Board: "b"})
	}
	if err := e.st.SyncCompanies(ctx, cos); err != nil {
		t.Fatal(err)
	}
	var all []*r39Opening
	enabled, calm := true, false
	src := r39Board{answer: func(slug string) (sources.Result, error) {
		mode := r.Intn(25)
		if calm {
			mode = 9
		}
		if mode == 0 {
			note("%s fails", slug)
			return sources.Result{}, errors.New("timeout")
		}
		var res sources.Result
		for i, o := range all {
			if fmt.Sprintf("emp%d", i%boards) != slug || o.on.After(e.clock) || !o.off.After(e.clock) {
				continue
			}
			if mode == 1 || mode == 2 && i%2 == 0 {
				continue // nothing, or a part
			}
			title, dep := o.name+" Go Backend Intern", "Go ve PostgreSQL ile servis geliştirecek stajyer aranıyor, "
			if !o.fits {
				title, dep = o.name+" Kasap", "Et reyonunda çalışacak usta kasap aranıyor, "
			}
			if o.seen.IsZero() {
				o.seen, o.seenOff = e.clock, !enabled
			}
			res.Jobs = append(res.Jobs, sources.RawJob{SourceID: o.name, URL: "https://x/" + o.name, Title: title, LocationText: "İstanbul",
				DescriptionHTML: "<p>" + dep + o.name + " numaralı ilan.</p>", EmploymentHint: "internship"})
		}
		if mode < 3 {
			note("%s answers with %d (mode %d)", slug, len(res.Jobs), mode)
		}
		return res, nil
	}}
	col := collect.New(e.st, sources.Registry{model.ATSGreenhouse: src}, collect.Options{Client: r39Doer{}, Now: e.now, Workers: 1})

	cfg := Settings{MaxExtractPerDay: 2 + r.Intn(4), MaxRerankPerDay: 2 + r.Intn(3), RerankTopK: 1 + r.Intn(4), Notify: true}
	e.enable(cfg)
	life, quit := context.WithCancel(ctx)
	defer func() { quit() }()
	restart := func() {
		quit()
		if _, err := e.st.ResetRunning(ctx); err != nil {
			t.Fatal(err)
		}
		life, quit = context.WithCancel(ctx)
		old := e.run
		e.run = New(e.st, old.Profile, pipe, e.eng)
		e.run.Now, e.run.Notify, e.run.Quiet = old.Now, old.Notify, old.Quiet
		if _, err := e.eng.Resume(life); err != nil {
			t.Fatal(err)
		}
		for e.eng.Active() {
			time.Sleep(time.Millisecond)
		}
	}
	id := func(o *r39Opening) (id int64) {
		_ = e.st.DB().QueryRow(`SELECT job_id FROM job_sources WHERE source_id = ?`, o.name).Scan(&id)
		return id
	}
	quiet, broken := false, false
	e.run.Quiet = func() bool { return quiet }
	e.run.Notify = func(title, body string) error {
		if broken {
			return errors.New("no permission")
		}
		if quiet || !enabled {
			bad("told %q while quiet=%v enabled=%v", title, quiet, enabled)
		}
		n, _ := strconv.Atoi(strings.Fields(title)[0])
		note("told %s: %s", title, strings.ReplaceAll(body, "\n", " | "))
		// The jobs behind the message are those marked with this time.
		e.sent = append(e.sent, strconv.Itoa(n))
		return nil
	}
	// The queue workers, one item at a time.
	work := func() {
		for range 10 {
			it, ok, err := e.st.ClaimNext(life, e.clock)
			if err != nil || !ok {
				return
			}
			var pl struct{ JobID int64 }
			_ = json.Unmarshal([]byte(it.Payload), &pl)
			err = pipe.ExtractJob(life, it.ID, pl.JobID)
			switch {
			case life.Err() != nil:
				return // resumed at the next start
			case err == nil:
				_ = e.st.CompleteItem(ctx, it.ID)
			default:
				final, _ := e.st.FailItem(ctx, it, err.Error(), e.clock.Add(30*time.Second*time.Duration(it.Attempts)))
				if final && llm.FaultOf(err) == llm.FaultRejected {
					_ = e.st.SetExtractionProviderFailed(ctx, pl.JobID, err.Error(), store.ProviderRejected)
				} else if final {
					_ = e.st.SetExtractionProviderFailed(ctx, pl.JobID, err.Error(), store.ProviderDown)
				}
			}
		}
	}
	tick := func(trigger string) {
		paid := prov.paid[ClassExtract] + prov.paid[ClassRerank]
		sent := len(e.sent)
		rep, err := e.run.Run(life, trigger)
		if err != nil && !errors.Is(err, ErrDisabled) && !errors.Is(err, context.Canceled) {
			note("run: %v", err)
		}
		if !enabled && prov.paid[ClassExtract]+prov.paid[ClassRerank] != paid {
			bad("spent while off")
		}
		if len(e.sent) > sent {
			if strconv.Itoa(rep.Notified) != e.sent[len(e.sent)-1] {
				bad("the message says %s, marked %d", e.sent[len(e.sent)-1], rep.Notified)
			}
		}
	}
	start := e.clock
	end := start.Add(21 * 24 * time.Hour)
	var lastFetch, provBack, offBack, brokenBack time.Time
	for e.clock.Before(end.Add(5 * 24 * time.Hour)) {
		calm = !e.clock.Before(end) // the last days: everything works again
		if !calm {
			if r.Intn(14) == 0 {
				o := &r39Opening{name: fmt.Sprintf("Posting-%d", len(all)+1), fits: r.Intn(4) > 0, on: e.clock, off: end.Add(20 * 24 * time.Hour)}
				if r.Intn(4) == 0 {
					o.off = e.clock.Add(time.Duration(r.Intn(200)) * time.Hour)
				}
				all = append(all, o)
				note("%s online, fits %v, until %s", o.name, o.fits, o.off.Format("01-02 15:04"))
			}
			if len(all) > 0 && r.Intn(20) == 0 {
				o := all[r.Intn(len(all))]
				if j := id(o); j != 0 && !o.touched && !o.hidden {
					switch r.Intn(3) {
					case 0:
						o.touched = true
						_ = e.st.SetUserState(ctx, j, model.StateSaved)
						note("%s saved", o.name)
					default:
						o.hidden, o.known = true, true
						_ = e.st.SetUserState(ctx, j, model.StateHidden)
						note("%s hidden", o.name)
					}
				}
			}
			switch r.Intn(40) {
			case 0:
				prov.err = &llm.APIError{Status: 402, Message: "quota"}
				provBack = e.clock.Add(time.Duration(1+r.Intn(40)) * time.Hour)
				note("provider over quota")
			case 1:
				prov.err = &llm.APIError{Status: 503, Message: "down"}
				provBack = e.clock.Add(time.Duration(1+r.Intn(20)) * time.Hour)
				note("provider down")
			case 2:
				if enabled {
					s := cfg
					if _, err := SaveSettings(ctx, e.st, s, e.clock); err != nil {
						t.Fatal(err)
					}
					enabled, offBack = false, e.clock.Add(time.Duration(1+r.Intn(30))*time.Hour)
					note("autopilot off")
				}
			case 3:
				broken, brokenBack = true, e.clock.Add(time.Duration(1+r.Intn(20))*time.Hour)
				note("notifications fail")
			case 4:
				prov.after = quit
				note("quit in the next call")
			case 5:
				prov.after = e.eng.Cancel
				note("stop in the next call")
			case 6:
				note("restart")
				restart()
			}
		}
		for _, o := range all {
			if o.hidden && (calm || r.Intn(3) == 0) {
				o.hidden = false
				_ = e.st.SetUserState(ctx, id(o), model.StateNew)
				note("%s taken back", o.name)
			}
		}
		if prov.err != nil && (calm || e.clock.After(provBack)) {
			prov.err = nil
			note("provider back")
		}
		if !enabled && (calm || e.clock.After(offBack)) {
			enabled = true
			s := cfg
			s.Enabled = true
			if _, err := SaveSettings(ctx, e.st, s, e.clock); err != nil {
				t.Fatal(err)
			}
			note("autopilot on")
		}
		if calm || e.clock.After(brokenBack) {
			broken = false
		}
		h := e.clock.In(Zone).Hour()
		quiet = h >= 22 || h < 8
		if life.Err() != nil {
			note("start again")
			restart()
		}
		if e.clock.Sub(lastFetch) >= 6*time.Hour || r.Intn(20) == 0 {
			lastFetch = e.clock
			if _, err := col.FetchAll(life); err != nil {
				t.Fatal(err)
			}
			tick("fetch")
		}
		for range 3 {
			work()
			tick("tick")
			e.clock = e.clock.Add(time.Minute)
		}
		for _, class := range []string{ClassExtract, ClassRerank} {
			n, _ := e.run.budget().Used(ctx, class, e.clock)
			if limit := map[string]int{ClassExtract: cfg.MaxExtractPerDay, ClassRerank: cfg.MaxRerankPerDay}[class]; n > limit {
				bad("%s: %d of %d used", class, n, limit)
			}
		}
		if r.Intn(24) == 0 && !calm {
			d := time.Duration(4+r.Intn(20)) * time.Hour
			note("asleep for %s", d)
			e.clock = e.clock.Add(d)
		} else {
			e.clock = e.clock.Add(time.Duration(20+r.Intn(60)) * time.Minute)
		}
	}
	days := int(e.clock.Sub(start)/(24*time.Hour)) + 2
	if prov.paid[ClassExtract] > days*cfg.MaxExtractPerDay || prov.paid[ClassRerank] > days*cfg.MaxRerankPerDay {
		bad("paid %v in %d days", prov.paid, days)
	}
	for k, n := range prov.perID {
		if n > 1 {
			bad("%s paid %d times", k, n)
		}
	}
	told, marked := 0, 0
	for _, n := range e.sent {
		k, _ := strconv.Atoi(n)
		told += k
	}
	_ = e.st.DB().QueryRow(`SELECT COUNT(*) FROM autopilot_jobs WHERE notified_at NOT IN ('', '-', 'closed')`).Scan(&marked)
	if told != marked {
		bad("%d jobs announced, %d different ones", told, marked)
	}
	for _, o := range all {
		var stage, reason, told string
		var closed int
		_ = e.st.DB().QueryRow(`SELECT a.stage, a.reason, a.notified_at, j.closed FROM autopilot_jobs a JOIN jobs j ON j.id = a.job_id WHERE j.id = ?`, id(o)).Scan(&stage, &reason, &told, &closed)
		if o.off.Before(e.clock) || o.touched || o.seen.IsZero() || o.seenOff {
			continue
		}
		if closed != 0 {
			bad("%s is online and closed", o.name)
		}
		if o.fits && (stage != StageRanked || told == "" || told == "closed" || told == notNotified && !o.known) {
			bad("%s fits and is online, but was not announced: %s %q %q", o.name, stage, reason, told)
		}
		if !o.fits && prov.perID[ClassExtract+" "+o.name] > 0 {
			bad("%s does not fit and was paid for", o.name)
		}
	}
}

type r39Doer struct{}

func (r39Doer) Do(*http.Request) (*http.Response, error) { panic("unused") }
