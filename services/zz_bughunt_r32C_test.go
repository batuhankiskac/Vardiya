package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math/rand"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/autopilot"
	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// r32State is what the user entered, keyed by things that survive a restart.
type r32State struct {
	notes, states, letters, views, watched, company, city map[string]string
	phone, variant, backupHours                           string
	mail                                                  bool // the invitation arrived
}

func (s r32State) clone() r32State {
	for _, m := range []*map[string]string{&s.notes, &s.states, &s.letters, &s.views, &s.watched, &s.company, &s.city} {
		if *m = maps.Clone(*m); *m == nil {
			*m = map[string]string{}
		}
	}
	return s
}

// r32World is one user over several starts of the app.
type r32World struct {
	*r15World
	t     testing.TB
	seed  int64
	b     *r15Board
	srv   *httptest.Server
	email *EmailService
	app   *AppService
	is    r32State
	gate  sync.RWMutex // user actions hold it shared, a backup alone
	mu    sync.Mutex   // guards is
	last  struct {
		sync.Mutex
		coll  model.FetchProgress
		match model.MatchProgress
		apply map[int64]ApplyProgress
	}
	apBase int
}

func (w *r32World) open() {
	w.r15World = r15Open(w.t, w.dirOr(), w.srv, w.prov0(), 5)
	bg := context.Background()
	keys := &llm.MemoryKeys{}
	w.email = NewEmailService(w.st, w.pipe, nil, keys)
	_ = keys.Set(keyIMAPPassword, "pw")
	w.email.bindPassword("imap.example.com")
	w.email.fetchResponses = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
		return emailimport.FetchResult{Messages: [][]byte{[]byte("From: HR <hr@postane.example>\r\nSubject: Interview invitation - Postane\r\nMessage-ID: <1@x>\r\nDate: " +
			time.Now().Add(time.Hour).Format(time.RFC1123Z) + "\r\n\r\nWe would like to invite you to an interview for the Night Clerk position at Postane.\r\n")}, State: emailimport.IMAPState{}}, nil
	}
	b, _ := json.Marshal(emailimport.IMAPConfig{Host: "imap.example.com", Port: 993, Username: "u@example.com", Folder: "INBOX", Security: emailimport.SecurityTLS, Senders: []string{"x@example.com"}})
	_ = w.st.SetSetting(bg, settingIMAPConfig, string(b))
	w.app = NewAppService(w.st, w.file, llm.NewManager(llm.NewDeps(w.st), keys))
	if _, err := w.src.AddCompany(bg, "Postane", model.ATSLever, "postane", ""); err != nil && !strings.Contains(err.Error(), i18n.L("svc.boardExists")) {
		w.t.Fatal(err)
	}
	w.eng.Emit = func(p model.MatchProgress) { w.last.Lock(); w.last.match = p; w.last.Unlock() }
	w.apply.Emit = func(p ApplyProgress) { w.last.Lock(); w.last.apply[p.JobID] = p; w.last.Unlock() }
	w.last.apply, w.last.match = map[int64]ApplyProgress{}, model.MatchProgress{}
}

var r32Dir sync.Map // world -> dir and provider kept over restarts

type r32Keep struct {
	dir  string
	prov *r15Prov
}

func (w *r32World) dirOr() string   { v, _ := r32Dir.Load(w); return v.(r32Keep).dir }
func (w *r32World) prov0() *r15Prov { v, _ := r32Dir.Load(w); return v.(r32Keep).prov }
func (w *r32World) id(k string) (id int64) {
	_ = w.st.DB().QueryRow(`SELECT job_id FROM job_sources WHERE source_id = ?`, k).Scan(&id)
	return id
}

// user runs one action of the user; f returns what it changed.
func (w *r32World) user(what string, f func() (func(*r32State), error)) {
	w.gate.RLock()
	defer w.gate.RUnlock()
	set, err := f()
	if err != nil {
		w.check(what, err)
		return
	}
	if set != nil {
		w.mu.Lock()
		set(&w.is)
		w.mu.Unlock()
	}
}

func (w *r32World) check(what string, err error) {
	if err == nil || w.ctx.Err() != nil && errors.Is(err, context.Canceled) {
		return
	}
	for _, ok := range []error{ErrFetchRunning, match.ErrBusy, autopilot.ErrRunning, autopilot.ErrDisabled, store.ErrNotFound} {
		if errors.Is(err, ok) {
			return
		}
	}
	w.t.Errorf("seed %d %s: %v", w.seed, what, err)
}

func (w *r32World) verify(when string) {
	bg := context.Background()
	bad := func(f string, a ...any) { w.t.Errorf("seed %d %s: "+f, append([]any{w.seed, when}, a...)...) }
	for k, n := range w.is.notes {
		if j, err := w.jobs.GetJob(bg, w.id(k)); err != nil || j.Notes != n {
			bad("notes of %s: %q, want %q %v", k, j.Notes, n, err)
		}
	}
	for k, s := range w.is.states {
		if j, err := w.jobs.GetJob(bg, w.id(k)); err != nil || string(j.UserState) != s {
			bad("state of %s: %q, want %q %v", k, j.UserState, s, err)
		}
	}
	for k, c := range w.is.city {
		if j, err := w.jobs.GetJob(bg, w.id(k)); err != nil || j.City != c {
			bad("city of %s: %q, want %q %v", k, j.City, c, err)
		}
	}
	for k, l := range w.is.letters {
		v, err := w.apply.Get(bg, w.id(k))
		switch {
		case err != nil:
			bad("package %s: %v", k, err)
		case l == "" && v != nil:
			bad("deleted package %s is back", k)
		case l != "" && (v == nil || !strings.Contains(v.Letter.Text, l)):
			bad("letter of %s lost", k)
		}
	}
	views, err := w.saved.List(bg)
	got := map[string]string{}
	for _, v := range views {
		got[v.Name] = v.Filter.Query
	}
	if err != nil || !maps.Equal(got, w.is.views) {
		bad("views %v, want %v %v", got, w.is.views, err)
	}
	got = map[string]string{}
	wl, err := w.src.Watchlist(bg)
	for _, c := range wl {
		got[c.Slug] = c.Name
	}
	if err != nil || !maps.Equal(got, w.is.watched) {
		bad("watchlist %v, want %v %v", got, w.is.watched, err)
	}
	for k, n := range w.is.company {
		if c, err := w.ins.CompanyCard(bg, k); err != nil || c.Notes != n {
			bad("company notes %q, want %q %v", c.Notes, n, err)
		}
	}
	p, err := w.file.Load()
	if err != nil || w.is.phone != "" && p.Basics.Phone != w.is.phone {
		bad("phone, want %q %v", w.is.phone, err)
	}
	if w.is.variant != "" && w.file.ActiveName() != w.is.variant {
		bad("variant %q, want %q", w.file.ActiveName(), w.is.variant)
	}
	if i, err := w.data.GetAutoBackupInfo(bg); err != nil || w.is.backupHours != "" && fmt.Sprint(i.Hours) != w.is.backupHours {
		bad("backup hours %d, want %s %v", i.Hours, w.is.backupHours, err)
	}
	if j, err := w.jobs.GetJob(bg, w.id("post-1")); w.is.mail && (err != nil || j.UserState != model.StateInterview) {
		bad("invitation lost: %s %v", j.UserState, err)
	}
	w.sound(when)
}

// sound checks the database whatever the user did.
func (w *r32World) sound(when string) {
	w.invariants(w.t, w.seed)
	for what, q := range map[string]string{
		"broken references":           `SELECT COUNT(*) FROM pragma_foreign_key_check`,
		"damaged database":            `SELECT COUNT(*) FROM pragma_integrity_check WHERE integrity_check <> 'ok'`,
		"unfinished rerank items":     `SELECT COUNT(*) FROM job_queue WHERE kind = 'rerank' AND state IN ('pending','running')`,
		"queue items without job":     `SELECT COUNT(*) FROM job_queue WHERE kind = 'extract' AND CAST(substr(key, 9) AS INTEGER) NOT IN (SELECT id FROM jobs)`,
		"mails of a missing job":      `SELECT COUNT(*) FROM email_responses WHERE job_id > 0 AND job_id NOT IN (SELECT id FROM jobs)`,
		"jobs without a source":       `SELECT COUNT(*) FROM jobs WHERE id NOT IN (SELECT job_id FROM job_sources)`,
		"autopilot jobs never moved":  `SELECT COUNT(*) FROM autopilot_jobs a JOIN jobs j ON j.id = a.job_id WHERE a.stage = 'extracting' AND j.extraction_status = 'queued' AND 'extract:'||j.id NOT IN (SELECT key FROM job_queue WHERE state IN ('pending','running'))`,
		"budget exceeded":             `SELECT COUNT(*) FROM autopilot_usage WHERE used > CASE class WHEN 'extract' THEN 25 ELSE 12 END OR used < 0`,
		"score without matched state": `SELECT COUNT(*) FROM jobs WHERE match_status = 'ranked' AND match_score IS NULL`,
		"other index than table":      `SELECT COUNT(*) FROM jobs j JOIN jobs_fts f ON f.rowid = j.id WHERE f.title <> vardiya_fold(j.title)`,
	} {
		var n int
		if err := w.st.DB().QueryRow(q).Scan(&n); err != nil || n > 0 {
			w.t.Errorf("seed %d %s: %d %s %v", w.seed, when, n, what, err)
		}
	}
	w.last.Lock()
	defer w.last.Unlock()
	if w.last.match.Active || w.coll.Progress().Running || w.pipeSvc.Progress(context.Background()).Active {
		w.t.Errorf("seed %d %s: progress says running: %+v", w.seed, when, w.last.match)
	}
}

func TestBughuntR32CManyStarts(t *testing.T) {
	seeds, from := 2, 1
	if v := os.Getenv("R32_SEEDS"); v != "" {
		fmt.Sscan(v, &seeds)
	}
	if v := os.Getenv("R32_FROM"); v != "" {
		fmt.Sscan(v, &from)
	}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer slog.SetDefault(old)
	defer i18n.SetCurrent(i18n.Current())
	for seed := int64(from); seed < int64(from+seeds); seed++ {
		r32Life(t, seed)
	}
}

func r32Life(t *testing.T, seed int64) {
	bg := context.Background()
	rnd := rand.New(rand.NewSource(seed))
	b := &r15Board{jobs: map[string][][2]string{"postane": {{"post-1", "Night Clerk"}}}, hit: make(chan string, 100)}
	for c := range 5 {
		for i := range 8 {
			n := fmt.Sprintf("co%d", c)
			b.jobs[n] = append(b.jobs[n], [2]string{fmt.Sprintf("%d-%d", c, i), fmt.Sprintf("Go Developer Intern %c%d", 'A'+c, i)})
		}
	}
	b.delay = 2 * time.Millisecond
	srv := httptest.NewServer(b)
	defer srv.Close()
	prov := &r15Prov{paid: map[string]int{}, n: map[string]int{}, delay: func() time.Duration { return time.Duration(rand.Intn(8)) * time.Millisecond }}
	w := &r32World{t: t, seed: seed, b: b, srv: srv, is: r32State{}.clone()}
	r32Dir.Store(w, r32Keep{t.TempDir(), prov})
	defer r32Dir.Delete(w)
	w.open()
	var saved r32State
	zip := ""
	var done atomic.Int64
	var ends []string
	for start := range 4 {
		if _, err := w.coll.FetchAll(bg); err != nil {
			t.Fatal(err)
		}
		if w.id("post-1") == 0 {
			t.Fatal("setup")
		}
		if j, _ := w.jobs.GetJob(bg, w.id("post-1")); j.UserState == model.StateNew {
			_ = w.jobs.SetUserState(bg, w.id("post-1"), model.StateApplied)
		}
		if _, err := w.apSvc.SaveSettings(bg, autopilot.Settings{Enabled: true, MaxExtractPerDay: 25, MaxRerankPerDay: 12, RerankTopK: 5}); err != nil {
			t.Fatal(err)
		}
		w.start(t)
		stop := make(chan struct{})
		var wg sync.WaitGroup
		actor := func(f func(r *rand.Rand)) {
			r := rand.New(rand.NewSource(rnd.Int63()))
			wg.Go(func() {
				for {
					select {
					case <-stop:
						return
					default:
					}
					f(r)
					done.Add(1)
					time.Sleep(time.Duration(r.Intn(4)) * time.Millisecond)
				}
			})
		}
		// Boards 0 and 1 belong to one actor each: the last write is known.
		for c := range 2 {
			actor(func(r *rand.Rand) {
				k := fmt.Sprintf("%d-%d", c, r.Intn(8))
				id := w.id(k)
				v := fmt.Sprint("note ", r.Int63())
				switch r.Intn(4) {
				case 0:
					w.user("notes", func() (func(*r32State), error) {
						return func(s *r32State) { s.notes[k] = v }, w.trk.SaveTracking(bg, id, model.TrackingUpdate{Notes: v, NextAction: v})
					})
				case 1:
					to := []string{"saved", "hidden", "applied", "interview", "new"}[r.Intn(5)]
					w.user("state", func() (func(*r32State), error) {
						return func(s *r32State) { s.states[k] = to }, w.jobs.SetUserState(bg, id, model.UserState(to))
					})
				case 2:
					w.user("city", func() (func(*r32State), error) {
						return func(s *r32State) { s.city[k] = v }, w.jobs.SetUserField(bg, id, "city", v)
					})
				}
			})
		}
		actor(func(r *rand.Rand) { // packages of board 2
			k := fmt.Sprintf("2-%d", r.Intn(8))
			w.user("package", func() (func(*r32State), error) {
				if _, err := w.apply.Generate(w.ctx, w.id(k), "en", ""); err != nil {
					return nil, err
				}
				text := fmt.Sprintf("Dear team, I would like to work with you, number %d.", r.Int63())
				if _, err := w.apply.SaveLetter(bg, w.id(k), text); err != nil {
					return nil, err
				}
				return func(s *r32State) { s.letters[k] = text }, nil
			})
			if r.Intn(3) == 0 {
				w.user("delete package", func() (func(*r32State), error) {
					return func(s *r32State) { s.letters[k] = "" }, w.apply.Delete(bg, w.id(k))
				})
			}
		})
		actor(func(r *rand.Rand) { // boards 3 and 4 are merged and retitled
			a, c := w.id(fmt.Sprintf("%d-%d", 3+r.Intn(2), r.Intn(8))), w.id(fmt.Sprintf("%d-%d", 3+r.Intn(2), r.Intn(8)))
			if r.Intn(2) == 0 {
				if a != c {
					err := w.qual.Merge(bg, a, c)
					if err != nil && !strings.Contains(err.Error(), "merge") && !strings.Contains(err.Error(), "irleş") {
						w.check("merge", err)
					}
				}
			} else {
				w.check("unmerge", w.qual.Unmerge(bg, a))
			}
			b.mu.Lock()
			n := fmt.Sprintf("co%d", 3+r.Intn(2))
			b.jobs[n][r.Intn(8)][1] = fmt.Sprintf("Go &amp; SQL Intern %s x%d", n, r.Intn(1e6))
			b.mu.Unlock()
			_, err := w.qual.Rescan(bg)
			w.check("rescan", err)
		})
		actor(func(r *rand.Rand) { // views, watchlist, company notes, settings
			v := fmt.Sprint("v", r.Intn(6))
			switch r.Intn(6) {
			case 0:
				w.user("view", func() (func(*r32State), error) {
					w.mu.Lock()
					_, have := w.is.views[v]
					w.mu.Unlock()
					if have {
						return nil, nil
					}
					_, err := w.saved.Create(bg, v, model.JobFilter{Query: v})
					return func(s *r32State) { s.views[v] = v }, err
				})
			case 1:
				w.user("views", func() (func(*r32State), error) {
					l, err := w.saved.List(bg)
					if err != nil || len(l) == 0 {
						return nil, err
					}
					x := l[r.Intn(len(l))]
					if r.Intn(3) == 0 {
						return func(s *r32State) { delete(s.views, x.Name) }, w.saved.Delete(bg, x.ID)
					}
					q := fmt.Sprint("q", r.Intn(1e6))
					return func(s *r32State) { s.views[x.Name] = q }, w.saved.UpdateFilter(bg, x.ID, model.JobFilter{Query: q})
				})
			case 2:
				w.user("watch", func() (func(*r32State), error) {
					return func(s *r32State) { s.watched["ornek-1"] = v }, w.src.WatchCompany(bg, "ornek-1", v)
				})
			case 3:
				w.user("unwatch", func() (func(*r32State), error) {
					return func(s *r32State) { delete(s.watched, "ornek-1") }, w.src.UnwatchCompany(bg, "ornek-1")
				})
			case 4:
				w.user("company notes", func() (func(*r32State), error) {
					return func(s *r32State) { s.company["ornek-2"] = v }, w.ins.SaveCompanyNotes(bg, "ornek-2", v)
				})
			case 5:
				h := []int{0, 24, 168}[r.Intn(3)]
				w.user("backup hours", func() (func(*r32State), error) {
					return func(s *r32State) { s.backupHours = fmt.Sprint(h) }, w.data.SetAutoBackupHours(bg, h)
				})
			}
			lang := []string{"tr", "en"}[r.Intn(2)]
			w.check("language", w.app.SetUIState(bg, "ui.language", lang))
			_, err := w.ins.Market(bg)
			w.check("market", err)
			_, err = NewTodayService(w.st, w.ap).Get(bg)
			w.check("today", err)
		})
		actor(func(r *rand.Rand) { // profile
			w.user("profile", func() (func(*r32State), error) {
				if r.Intn(4) == 0 {
					w.mu.Lock()
					cur := w.is
					w.mu.Unlock()
					if cur.variant == "" {
						_, err := w.prof.CreateVariant(bg, "other")
						return func(s *r32State) { s.variant = "other" }, err
					}
				}
				p, err := w.file.Load()
				if err != nil {
					return nil, err
				}
				p.Basics.Phone = fmt.Sprintf("+90 555 000 %04d", r.Intn(9999))
				if res := w.prof.Save(bg, *p); !res.OK {
					return nil, errors.New(res.Error)
				}
				return func(s *r32State) { s.phone = p.Basics.Phone }, nil
			})
		})
		actor(func(r *rand.Rand) { // mail
			w.user("mail", func() (func(*r32State), error) {
				_, err := w.email.CheckResponses(bg)
				return func(s *r32State) { s.mail = true }, err
			})
			time.Sleep(20 * time.Millisecond)
		})
		actor(func(r *rand.Rand) { w.check("fetch", w.src.FetchAll()) })
		actor(func(r *rand.Rand) {
			id := func() int64 { return w.id(fmt.Sprintf("%d-%d", r.Intn(5), r.Intn(8))) }
			w.check("match", w.matchSvc.Start(bg, []int64{id(), id()}, r.Intn(2) == 0, r.Intn(3) == 0))
			_, err := w.pipeSvc.ExtractJobs(bg, []int64{id()}, r.Intn(3) == 0)
			if err != nil && !strings.Contains(err.Error(), "provider") && !strings.Contains(err.Error(), "sağlayıcı") {
				w.check("extract", err)
			}
			if r.Intn(10) == 0 {
				w.matchSvc.Cancel()
			}
		})
		actor(func(r *rand.Rand) {
			_, err := w.ap.Run(w.ctx, "tick")
			if w.ctx.Err() == nil && !errors.Is(err, context.Canceled) { // the match actor cancels its scoring now and then; Loop ignores that too
				w.check("autopilot", err)
			}
		})
		actor(func(r *rand.Rand) { // provider settings
			cfg := model.ProviderConfig{ID: "fake", Name: "Fake", Kind: "openai", Preset: "openai", BaseURL: "https://example.com", Model: "m", MaxConcurrency: 1 + r.Intn(4)}
			_, err := w.set.SaveProvider(bg, cfg, "")
			w.check("provider", err)
			_, err = w.set.Usage(bg)
			w.check("usage", err)
			time.Sleep(10 * time.Millisecond)
		})
		actor(func(r *rand.Rand) { // backup
			time.Sleep(time.Duration(50+r.Intn(100)) * time.Millisecond)
			w.gate.Lock()
			defer w.gate.Unlock()
			z := filepath.Join(w.dir, fmt.Sprintf("b%d.zip", r.Int63()))
			if _, err := backup.Export(bg, w.st.DB(), w.dir, collect.AppVersion, z); err != nil {
				w.check("backup", err)
				return
			}
			w.mu.Lock()
			zip, saved = z, w.is.clone()
			w.mu.Unlock()
		})
		time.Sleep(time.Duration(250+rnd.Intn(300)) * time.Millisecond)
		end := []string{"quit", "idle", "restore", "reset", "quit"}[rnd.Intn(5)]
		if zip == "" && end == "restore" {
			end = "quit"
		}
		ends = append(ends, end)
		if end != "idle" { // the window is closed in the middle of all this
			w.cancel()
			w.eng.Cancel()
		}
		close(stop)
		wg.Wait()
		switch end {
		case "restore":
			if _, err := w.data.ApplyImport(bg, zip); err != nil {
				t.Errorf("seed %d restore: %v", seed, err)
			}
			w.is = saved.clone()
		case "reset":
			if _, err := w.data.ResetDB(bg); err != nil {
				t.Errorf("seed %d reset: %v", seed, err)
			}
			// BK-5: the reset drops only the database. The profile file, the
			// active variant pointer and the variant files all stay, so the
			// phone and the active variant survive too.
			w.is = r32State{phone: w.is.phone, variant: w.is.variant}.clone()
		case "idle":
			r15Wait(t, 30*time.Second, fmt.Sprintf("seed %d idle", seed), w.quiet)
			time.Sleep(60 * time.Millisecond)
			w.verify(fmt.Sprintf("start %d idle", start))
			w.cancel()
		}
		r15Wait(t, 20*time.Second, "stop", func() bool { return !w.eng.Active() && !w.coll.Progress().Running && !w.ap.Running() })
		time.Sleep(50 * time.Millisecond)
		w.st.Close()
		if _, err := backup.ApplyPending(w.dir); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		w.open()
		if end != "reset" {
			w.start(t)
			r15Wait(t, 30*time.Second, fmt.Sprintf("seed %d idle after %s", seed, end), w.quiet)
			time.Sleep(60 * time.Millisecond)
			w.verify(fmt.Sprintf("start %d after %s", start, end))
			w.cancel()
			time.Sleep(20 * time.Millisecond)
			w.st.Close()
			w.open()
		}
	}
	t.Logf("seed %d: %d actions, %v; %d notes, %d letters, %d views", seed, done.Load(), ends, len(w.is.notes), len(w.is.letters), len(w.is.views))
	w.cancel()
	w.st.Close()
}

// Another program holds the database (or the disk is full) while answers
// arrive. Once it lets go everything goes on without a restart.
func TestBughuntR32CDatabaseBusyDuringWork(t *testing.T) {
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer slog.SetDefault(old)
	bg := context.Background()
	w, _, _ := r15Setup(t, 2, 6)
	if _, err := w.coll.FetchAll(bg); err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.DB().Exec(`PRAGMA busy_timeout = 20`); err != nil {
		t.Fatal(err)
	}
	other, err := sql.Open("sqlite", "file:"+store.URIPath(filepath.Join(w.dir, "vardiya.db")))
	if err != nil {
		t.Fatal(err)
	}
	other.SetMaxOpenConns(1)
	defer other.Close()
	w.prov.delay = func() time.Duration { return 30 * time.Millisecond }
	w.start(t)
	ids := []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	if _, err := w.pipeSvc.ExtractJobs(bg, ids, false); err != nil {
		t.Fatal(err)
	}
	if err := w.matchSvc.Start(bg, ids, true, false); err != nil {
		t.Fatal(err)
	}
	r15Wait(t, 5*time.Second, "work", func() bool {
		var n int
		_ = w.st.DB().QueryRow(`SELECT COUNT(DISTINCT kind) FROM job_queue WHERE state = 'running'`).Scan(&n)
		return n == 2
	})
	r15Wait(t, 5*time.Second, "lock", func() bool { _, err := other.Exec(`BEGIN IMMEDIATE`); return err == nil })
	r15Wait(t, 10*time.Second, "the match run ends", func() bool { return !w.eng.Active() })
	if _, err := other.Exec(`COMMIT`); err != nil {
		t.Fatal(err)
	}
	count := func(q string) (n int) { _ = w.st.DB().QueryRow(q).Scan(&n); return n }
	r15Wait(t, 15*time.Second, "extraction", func() bool { return !w.pipeSvc.Progress(bg).Active })
	if n := count(`SELECT COUNT(*) FROM jobs WHERE extraction_status = 'done'`); n != 12 {
		t.Errorf("%d of 12 jobs analysed", n)
	}
	if err := w.matchSvc.Start(bg, ids, true, false); err != nil {
		t.Fatal(err)
	}
	r15Wait(t, 15*time.Second, "second match", func() bool { return !w.eng.Active() })
	if n := count(`SELECT COUNT(*) FROM jobs WHERE match_status = 'ranked'`); n != 12 {
		t.Errorf("%d of 12 jobs scored", n)
	}
}

// A question to the database that fails is not "the provider does not exist".
func TestBughuntR32CProviderNotReadIsNotMissing(t *testing.T) {
	w, _, _ := r15Setup(t, 1, 1)
	m := llm.NewManager(llm.NewDeps(w.st), w.keys)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.RunOn(ctx, "fake", llm.Task{Name: "x"}, llm.Request{User: "x"}); llm.IsPermanent(err) || !errors.Is(err, context.Canceled) {
		t.Errorf("closing the app: %v", err)
	}
	if _, err := m.RunOn(context.Background(), "gone", llm.Task{Name: "x"}, llm.Request{User: "x"}); !llm.IsPermanent(err) {
		t.Errorf("no such provider: %v", err)
	}
}
