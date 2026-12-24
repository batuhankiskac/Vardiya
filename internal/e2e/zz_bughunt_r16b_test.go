package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/autopilot"
	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/insights"
	"github.com/batuhankiskac/vardiya/internal/interview"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/services"
)

func r16Services(w *world, st *store.Store) map[string]func() (any, error) {
	prof := func() (*profile.Profile, error) { return w.profile, nil }
	f := profile.File{Path: w.profPath}
	eng := match.NewEngine(st, w.llm, prof)
	ap := autopilot.New(st, prof, w.pipe, eng)
	w.apply.Store = st
	ins := services.NewInsightsService(&insights.Engine{Store: st, Profile: prof, LLM: w.llm}, &interview.Engine{Store: st, Profile: prof, LLM: w.llm}, st)
	js, tr, ms := services.NewJobService(st), services.NewTrackerService(st), services.NewMatchService(eng, st, f)
	src := services.NewSourceService(st, w.coll, nil)
	ps := services.NewProfileService(f, st, w.llm)
	pr := services.NewProgramsService(st, prof, nil)
	q := services.NewQualityService(st)
	as := services.NewApplyService(w.apply, st, f)
	set := services.NewSettingsService(st, w.llm)
	var first int64
	st.DB().QueryRow(`SELECT COALESCE(MIN(id),0) FROM jobs`).Scan(&first)
	m := map[string]func() (any, error){
		"list":        func() (any, error) { return js.ListJobs(ctx, model.JobFilter{}, model.Page{Limit: 200}) },
		"tracked":     func() (any, error) { return tr.ListTracked(ctx) },
		"deadlines":   func() (any, error) { return tr.Deadlines(ctx) },
		"weekly":      func() (any, error) { return tr.WeeklySummary(ctx) },
		"today":       func() (any, error) { return services.NewTodayService(st, ap).Get(ctx) },
		"skills":      func() (any, error) { return ins.Skills(ctx, "all", 0) },
		"skillsPrefs": func() (any, error) { return ins.Skills(ctx, "prefs", 0) },
		"skillsTop":   func() (any, error) { return ins.Skills(ctx, "top", 0) },
		"market":      func() (any, error) { return ins.Market(ctx) },
		"funnel":      func() (any, error) { return ins.Funnel(ctx) },
		"plans":       func() (any, error) { return ins.Plans(ctx) },
		"salary":      func() (any, error) { return ins.Salary(ctx, "all", 0) },
		"sources":     func() (any, error) { return src.ListSources(ctx) },
		"custom":      func() (any, error) { return src.CustomSources(), nil },
		"watch":       func() (any, error) { return src.Watchlist(ctx) },
		"youthall":    func() (any, error) { return src.YouthallStatus(ctx) },
		"match":       func() (any, error) { return ms.Status(ctx) },
		"profile":     func() (any, error) { return ps.Get(ctx) },
		"example":     func() (any, error) { return ps.ExampleNamed(ctx, "nurse") },
		"variants":    func() (any, error) { return ps.Variants(ctx) },
		"weak":        func() (any, error) { return ps.WeakBullets(ctx) },
		"prefs":       func() (any, error) { return ps.SuggestPrefs(ctx) },
		"programs":    func() (any, error) { return pr.List(ctx) },
		"rescan":      func() (any, error) { return q.Rescan(ctx) },
		"apps":        func() (any, error) { return as.List(ctx) },
		"applyStatus": func() (any, error) { return as.Status(ctx), nil },
		"settings":    func() (any, error) { return set.Snapshot(ctx) },
		"usage":       func() (any, error) { return set.Usage(ctx) },
		"saved":       func() (any, error) { return services.NewSavedSearchService(st).List(ctx) },
		"data":        func() (any, error) { return services.NewDataService(st, w.dir, "1").Info(), nil },
		"remind":      func() (any, error) { return services.NewRemindService(st).Permission(), nil },
	}
	if first > 0 {
		m["job"] = func() (any, error) { return js.GetJob(ctx, first) }
		m["dups"] = func() (any, error) { return q.Duplicates(ctx, first) }
		m["tracking"] = func() (any, error) { return tr.GetTracking(ctx, first) }
		m["card"] = func() (any, error) { return ins.CompanyCardForJob(ctx, first) }
		m["package"] = func() (any, error) { return as.Get(ctx, first) }
		m["interview"] = func() (any, error) { return ins.Interview(ctx, first) }
	}
	return m
}

func r16Matched(s string) int {
	var m services.MatchStatus
	json.Unmarshal([]byte(s), &m)
	return m.Matched
}

// nulls lists the paths of nil slices and maps in v.
func nulls(path string, v reflect.Value, out map[string]bool) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			nulls(path, v.Elem(), out)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				nulls(path+"."+v.Type().Field(i).Name, v.Field(i), out)
			}
		}
	case reflect.Slice:
		if v.IsNil() {
			out[path] = true
		}
		for i := 0; i < v.Len(); i++ {
			nulls(path+"[]", v.Index(i), out)
		}
	case reflect.Map:
		if v.IsNil() {
			out[path] = true
		}
	}
}

func r16Dump(t *testing.T, calls map[string]func() (any, error), tag string) map[string]string {
	res := map[string]string{}
	miss := map[string]bool{}
	for k, f := range calls {
		v, err := f()
		if err != nil {
			t.Errorf("%s %s: %v", tag, k, err)
			continue
		}
		nulls(k, reflect.ValueOf(v), miss)
		b, _ := json.MarshalIndent(v, "", " ")
		res[k] = string(b)
		if d := os.Getenv("R16DUMP"); d != "" {
			os.MkdirAll(filepath.Join(d, tag), 0o755)
			os.WriteFile(filepath.Join(d, tag, k+".json"), b, 0o644)
		}
	}
	for p := range miss {
		t.Logf("NULL %s %s", tag, p)
	}
	return res
}

func TestBughuntR16BJourneyServices(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	for _, lang := range []string{"tr", "en"} {
		t.Run(lang, func(t *testing.T) {
			w := newWorld(t)
			i18n.SetCurrent(lang)
			w.st.SetSetting(ctx, i18n.SettingKey, lang)
			w.clock = time.Now().UTC().Add(-time.Minute)
			r16Dump(t, r16Services(w, w.st), lang+"-empty")
			w.site.set(&w.site.remotive, r11bRemotive)
			w.fetchAll()
			if _, err := w.pipe.EnqueueFiltered(ctx, model.JobFilter{}, false, 500); err != nil {
				t.Fatal(err)
			}
			w.runQueue(20 * time.Second)
			ids, _ := w.st.JobIDs(ctx, model.JobFilter{}, 0)
			if _, err := w.match.Execute(ctx, match.RunRequest{IDs: ids}); err != nil {
				t.Fatal(err)
			}
			a, b := w.jobByTitle("Go Backend Intern"), w.jobByTitle("Backend Intern (Go)")
			if err := w.st.MergeJobs(ctx, b.ID, a.ID, model.FormatTime(w.now())); err != nil {
				t.Fatal(err)
			}
			if _, err := w.apply.Generate(ctx, a.ID, lang, "", nil); err != nil {
				t.Fatal(err)
			}
			if _, err := w.apply.SetStatus(ctx, a.ID, "applied"); err != nil {
				t.Fatal(err)
			}
			if err := w.st.SetUserState(ctx, a.ID, model.StateInterview); err != nil {
				t.Fatal(err)
			}
			w.st.SaveTracking(ctx, a.ID, model.TrackingUpdate{Notes: "not", NextActionAt: model.FormatTime(time.Now().Add(30 * time.Hour))})
			calls := r16Services(w, w.st)
			if _, err := calls["rescan"](); err != nil { // closes old postings
				t.Fatal(err)
			}
			before := r16Dump(t, calls, lang+"-full")
			// recounts
			q := func(s string) (n int) { w.st.DB().QueryRow(s).Scan(&n); return }
			var today autopilot.Today
			json.Unmarshal([]byte(before["today"]), &today)
			var mk insights.MarketReport
			json.Unmarshal([]byte(before["market"]), &mk)
			var fu insights.FunnelReport
			json.Unmarshal([]byte(before["funnel"]), &fu)
			var wk model.WeeklySummary
			json.Unmarshal([]byte(before["weekly"]), &wk)
			const vis = ` AND id NOT IN (SELECT job_id FROM job_merges)`
			for _, c := range []struct {
				n         string
				got, want int
			}{
				{"market open", mk.Open, q(`SELECT COUNT(*) FROM jobs WHERE closed=0 AND user_state<>'hidden'` + vis)},
				{"funnel discovered", fu.Totals.Discovered, q(`SELECT COUNT(*) FROM jobs WHERE 1=1` + vis)},
				{"funnel interview", fu.Totals.Interview, 1}, {"funnel applied", fu.Totals.Applied, 1},
				{"weekly applied", wk.Applied, 1}, {"weekly responses", wk.Responses, 1}, {"weekly interviews", wk.Interviews, 1},
				{"match matched", r16Matched(before["match"]), q(`SELECT COUNT(*) FROM jobs WHERE match_status<>''` + vis)},
				{"today new", today.Since.NewJobs, q(`SELECT COUNT(*) FROM jobs WHERE 1=1` + vis)},
				{"today unscored", today.Unscored, q(`SELECT COUNT(*) FROM jobs WHERE closed=0 AND user_state='new' AND match_status=''` + vis)},
			} {
				if c.got != c.want {
					t.Errorf("%s = %d, database has %d", c.n, c.got, c.want)
				}
			}
			// backup -> reset -> import
			zip := filepath.Join(t.TempDir(), "b.zip")
			man, err := backup.Export(ctx, w.st.DB(), w.dir, "1", zip)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("manifest %+v", man)
			ds := services.NewDataService(w.st, w.dir, "1")
			if _, err := ds.ResetDB(ctx); err != nil {
				t.Fatal(err)
			}
			w.st.Close()
			reopen := func(kind string) {
				k, err := backup.ApplyPending(w.dir)
				if err != nil || k != kind {
					t.Fatalf("pending %q %v", k, err)
				}
				if w.st, err = store.Open(filepath.Join(w.dir, "vardiya.db")); err != nil {
					t.Fatal(err)
				}
				w.llm = llm.NewManager(llm.NewDeps(w.st), w.keys)
			}
			reopen("reset")
			if err := w.st.SyncCompanies(ctx, companies()); err != nil {
				t.Fatal(err)
			}
			r16Dump(t, r16Services(w, w.st), lang+"-reset")
			if _, err := services.NewDataService(w.st, w.dir, "1").ApplyImport(ctx, zip); err != nil {
				t.Fatal(err)
			}
			w.st.Close()
			reopen("restore")
			after := r16Dump(t, r16Services(w, w.st), lang+"-restored")
			vol := regexp.MustCompile(`"(generatedAt|dir|latencyMs)": .*`)
			for k, v := range before {
				if k == "data" || k == "rescan" {
					continue
				}
				if vol.ReplaceAllString(v, "") != vol.ReplaceAllString(after[k], "") {
					t.Errorf("%s differs after restore", k)
				}
			}
		})
	}
}
