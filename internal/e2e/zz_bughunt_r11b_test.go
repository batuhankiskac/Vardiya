package e2e

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/apply"
	"github.com/batuhankiskac/vardiya/internal/autopilot"
	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/insights"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/startup"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

const r11bRemotive = `{"jobs":[
 {"id":1,"url":"https://remotive.com/j/1","title":"Go Backend Intern","company_name":"Orbit Labs","category":"Software Development","tags":["go"],"job_type":"internship",
  "publication_date":"2026-12-20T10:00:00","candidate_required_location":"Worldwide","salary":"","description":"<p>Remote Go internship with PostgreSQL and REST. Go is a must. Apply before 31.12.2026.</p>"},
 {"id":2,"url":"https://remotive.com/j/2","title":"Backend Intern (Go)","company_name":"Orbit Labs Inc","category":"Software Development","tags":["go"],"job_type":"internship",
  "publication_date":"2026-12-20T10:00:00","candidate_required_location":"Worldwide","salary":"","description":"<p>Remote Go internship with PostgreSQL and REST. Go is a must. Apply before 31.12.2026.</p>"},
 {"id":3,"url":"https://remotive.com/j/3","title":"Software Engineer Intern","company_name":"Quasar","category":"Software Development","tags":["go"],"job_type":"internship",
  "publication_date":"2026-12-20T10:00:00","candidate_required_location":"Worldwide","salary":"","description":"<p>Go internship, SQL, REST services and Linux for students.</p>"}]}`

func TestBughuntR11BJourney(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst binary not installed")
	}
	w := newWorld(t)
	w.clock = time.Now().UTC().Add(-time.Minute)
	variant := "main"
	w.apply.Variant = func() string { return variant }
	prof := func() (*profile.Profile, error) { return w.profile, nil }
	ap := autopilot.New(w.st, prof, w.pipe, w.match)
	ap.Now = w.now
	var sent []string
	ap.Notify = func(title, body string) error { sent = append(sent, title+"\n"+body); return nil }
	s := autopilot.DefaultSettings()
	s.Enabled = true
	if _, err := autopilot.SaveSettings(ctx, w.st, s, w.now()); err != nil {
		t.Fatal(err)
	}
	if err := match.SaveSettings(ctx, w.st, func() match.Settings { m := match.LoadSettings(ctx, w.st); m.Threshold = 50; return m }()); err != nil {
		t.Fatal(err)
	}
	w.site.set(&w.site.remotive, r11bRemotive)
	w.fetchAll()
	for i := 0; i < 4; i++ {
		rep, err := ap.Run(ctx, "fetch")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("run %d: %+v", i, rep)
		w.runQueue(10 * time.Second)
	}
	t.Logf("notified: %q", sent)
	if len(sent) == 0 {
		t.Fatal("nothing notified")
	}
	a, b, c := w.jobByTitle("Go Backend Intern"), w.jobByTitle("Backend Intern (Go)"), w.jobByTitle("Software Engineer Intern")
	for _, j := range []model.Job{a, b, c} {
		t.Logf("%d %s ext=%s match=%s %.0f deadline=%s", j.ID, j.Title, j.ExtractionStatus, j.MatchStatus, j.MatchScore, j.DeadlineAt)
		if j.MatchStatus != model.MatchRanked {
			t.Errorf("%s not ranked", j.Title)
		}
	}
	if a.DeadlineAt != "2026-12-31T20:59:59Z" {
		t.Errorf("deadline %q", a.DeadlineAt)
	}
	// Merge in the middle: b is starred, then folded into a.
	if err := w.st.SetUserState(ctx, b.ID, model.StateSaved); err != nil {
		t.Fatal(err)
	}
	if err := w.st.MergeJobs(ctx, b.ID, a.ID, model.FormatTime(w.now())); err != nil {
		t.Fatal(err)
	}
	if j, _ := w.st.GetJob(ctx, a.ID); j.UserState != model.StateSaved || len(j.Postings) != 2 {
		t.Errorf("after merge: %s, %d postings", j.UserState, len(j.Postings))
	}
	// Package, edits, variant switch, export.
	v, err := w.apply.Generate(ctx, a.ID, "en", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	var ed []apply.BulletEdit
	for _, x := range v.BulletViews {
		ed = append(ed, apply.BulletEdit{FactID: x.FactID, Text: x.Text})
	}
	ed[0].Text = "Added pagination to a Go REST service."
	if _, err := w.apply.SaveCV(ctx, a.ID, ed); err != nil {
		t.Fatal(err)
	}
	if _, err := w.apply.SaveLetter(ctx, a.ID, "Dear team, my own letter."); err != nil {
		t.Fatal(err)
	}
	folder, pdf, err := w.apply.WriteFiles(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	txt, _ := os.ReadFile(filepath.Join(folder, "cv-metin.txt"))
	let, _ := os.ReadFile(filepath.Join(folder, "on-yazi.txt"))
	if !strings.Contains(string(txt), ed[0].Text) || !strings.Contains(string(let), "my own letter") {
		t.Errorf("export lacks the edits:\n%s\n%s", txt, let)
	}
	t.Log(pdf)
	if _, err := w.apply.SetStatus(ctx, a.ID, apply.StatusApplied); err != nil {
		t.Fatal(err)
	}
	// Refetch must not disturb it; the merged copy stays away.
	w.fetchAll()
	if n := countTitle(w.list(model.JobFilter{}), b.Title); n != 0 {
		t.Error("merged copy is back after a fetch")
	}
	// Follow-up at day 7.
	var notes []tracker.Notice
	ck := &tracker.Checker{Store: w.st, Now: func() time.Time { return time.Now().Add(7*24*time.Hour + time.Hour) }, Send: func(n tracker.Notice) error { notes = append(notes, n); return nil }}
	if _, err := ck.Run(ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("notices %+v", notes)
	fu := 0
	for _, n := range notes {
		if strings.HasPrefix(n.Key, "followup:") {
			fu++
		}
	}
	if fu != 1 {
		t.Errorf("follow-ups = %d", fu)
	}
	check := func(st *store.Store, where string) {
		t.Helper()
		rows, err := st.FunnelJobs(ctx)
		if err != nil {
			t.Fatal(err)
		}
		f := insights.Funnel(rows)
		d, err := autopilot.BuildDigest(ctx, st, 50, time.Now().Add(time.Second))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: totals %+v", where, f.Totals)
		if f.Totals.Applied != 1 || f.Totals.Saved != 1 || f.Totals.Preparing != 1 || f.Totals.Interview != 1 || f.Totals.Offer != 1 || f.Totals.ResponseRate != 1 {
			t.Errorf("%s: funnel %+v", where, f.Totals)
		}
		if len(d.Applied) != 1 || len(d.Responses) != 2 || d.Summary.Applied != 1 || d.Summary.Responses != 1 {
			t.Errorf("%s: digest applied %d responses %d summary %+v", where, len(d.Applied), len(d.Responses), d.Summary)
		}
		if d.NewJobs != f.Totals.Discovered {
			t.Errorf("%s: digest %d new, funnel %d", where, d.NewJobs, f.Totals.Discovered)
		}
	}
	for _, s := range []model.UserState{model.StateInterview, model.StateOffer} {
		if err := w.st.SetUserState(ctx, a.ID, s); err != nil {
			t.Fatal(err)
		}
	}
	check(w.st, "live")

	// Backup, reset, restore, continue.
	dest := filepath.Join(t.TempDir(), "b.zip")
	if _, err := backup.Export(ctx, w.st.DB(), w.dir, "test", dest); err != nil {
		t.Fatal(err)
	}
	w.st.Close()
	if err := backup.StageReset(w.dir); err != nil {
		t.Fatal(err)
	}
	if k, err := backup.ApplyPending(w.dir); err != nil || k != "reset" {
		t.Fatal(k, err)
	}
	empty, err := store.Open(filepath.Join(w.dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	if l, _ := empty.ListJobs(ctx, model.JobFilter{}, model.Page{}); l.Total != 0 {
		t.Error("reset kept jobs")
	}
	empty.Close()
	if _, err := backup.StageImport(dest, w.dir); err != nil {
		t.Fatal(err)
	}
	if k, err := backup.ApplyPending(w.dir); err != nil || k != "restore" {
		t.Fatal(k, err)
	}
	st, err := store.Open(filepath.Join(w.dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	check(st, "restored")
	ap2 := autopilot.New(st, prof, w.pipe, w.match)
	before := len(sent)
	ap2.Notify = func(title, body string) error { sent = append(sent, title+body); return nil }
	ap2.Extract, ap2.Match = noExtract{}, nil
	ap2.Now = w.now
	if rep, err := ap2.Run(ctx, "tick"); err != nil || len(sent) != before {
		t.Errorf("after restore: %+v %v %q", rep, err, sent[before:])
	}
	var again []tracker.Notice
	ck2 := &tracker.Checker{Store: st, Now: ck.Now, Send: func(n tracker.Notice) error { again = append(again, n); return nil }}
	if _, err := ck2.Run(ctx); err != nil || len(again) != 0 {
		t.Errorf("reminders repeated after restore: %+v %v", again, err)
	}
	row, err := st.GetApplication(ctx, a.ID)
	if err != nil || !strings.Contains(row.Letter, "my own letter") {
		t.Errorf("package after restore: %+v %v", row, err)
	}
	if _, err := os.Stat(row.PDFPath); err != nil {
		t.Errorf("pdf after restore: %v", err)
	}
}

type noExtract struct{}

func (noExtract) EnqueueExtraction(context.Context, []int64, bool, int) (int, error) { return 0, nil }

// A v0.7 database (migrations up to 1003) with rows in every feature table.
func TestBughuntR11BUpgradeFromV07(t *testing.T) {
	versions, files := migrationFiles(t)
	path := filepath.Join(t.TempDir(), "old.db")
	raw, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	raw.SetMaxOpenConns(1)
	ex := func(q string, a ...any) {
		t.Helper()
		if _, err := raw.Exec(q, a...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	ex(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')))`)
	for _, v := range versions {
		if v > 1003 {
			break
		}
		b, _ := os.ReadFile(files[v])
		ex(string(b))
		ex(`INSERT INTO schema_migrations(version,name) VALUES (?,?)`, v, filepath.Base(files[v]))
	}
	ex(`INSERT INTO companies(slug,name,ats,board,country) VALUES ('acme','Acme','lever','acme','TR'),('kariyer','Kariyer.net','kariyer','feed','TR')`)
	job := func(id int, src, slug, company, title, role, sen, state, deadline, salary, seen string) {
		ex(`INSERT INTO jobs(id,canonical_key,source,source_id,url,title,company,company_slug,city,country,remote,employment_type,description_text,deadline_at,
			first_seen_at,last_seen_at,closed,user_state,role_category,seniority,salary_text,match_score,match_status,extraction_status,field_src)
			VALUES (?,?,?,?,?,?,?,?,'İstanbul','TR','onsite','full_time','Uzun açıklama metni',?,?,?,0,?,?,?,?,70,'ranked','done','{"role_category":"llm"}')`,
			id, slug+"|"+title, src, id, "https://x.example/"+title, title, company, slug, deadline, seen, seen, state, role, sen, salary)
		ex(`INSERT INTO job_sources(source,company_slug,source_id,job_id,url,first_seen_at,last_seen_at,active) VALUES (?,?,?,?,?,?,?,1)`, src, slug, id, id, "https://x.example/"+title, seen, seen)
	}
	job(1, "lever", "acme", "Acme", "Muhasebe Uzmanı", "business", "staff", "applied", "2027-01-05T23:59:59Z", "35.000 - 45.000 TL net", "2026-12-01T10:00:00Z")
	job(2, "kariyer", "kariyer", "Beta Hastanesi", "Hemşire", "healthcare", "mid", "saved", "2027-01-06T23:59:59Z", "", "2026-12-01T10:00:00Z")
	job(3, "kariyer", "kariyer", "Acme", "Muhasebe Uzmani", "business", "", "new", "", "", "2026-12-02T10:00:00Z")
	ex(`INSERT INTO job_merges(job_id,into_id,merged_at) VALUES (3,1,'2026-12-03T00:00:00Z')`)
	ex(`INSERT INTO job_state_history(job_id,from_state,to_state,at) VALUES (1,'new','applied','2026-12-10T10:00:00Z')`)
	ex(`INSERT INTO job_tracking(job_id,next_action,next_action_at,contact,deadline_at,updated_at) VALUES (2,'Ara','2026-12-30T09:00:00Z','','','2026-12-10T10:00:00Z')`)
	ex(`INSERT INTO applications(job_id,status,lang,selection,bullets,letter,answers,profile_version,created_at,updated_at) VALUES (1,'applied','tr','{}','[]','{"text":"Mektup"}','[]','v','2026-12-10T10:00:00Z','2026-12-10T10:00:00Z')`)
	ex(`INSERT INTO saved_searches(name,filter,created_at,last_viewed_at) VALUES ('Ofis','{"roleCategories":["business"]}','2026-12-01T00:00:00Z','2026-12-01T00:00:00Z')`)
	ex(`INSERT INTO watched_companies(company_slug,company_name) VALUES ('kariyer','Beta Hastanesi'),('acme','Acme')`)
	ex(`INSERT INTO company_notes(company_slug,notes,updated_at) VALUES ('kariyer','iyi hastane','2026-12-01T00:00:00Z')`)
	ex(`INSERT INTO email_responses(message_id,job_id,kind,created_at) VALUES ('m1',1,'received','2026-12-11T00:00:00Z')`)
	ex(`INSERT INTO autopilot_jobs(job_id,stage,discovered_at,updated_at) VALUES (2,'ranked','2026-12-01T10:00:00Z','2026-12-01T10:00:00Z')`)
	raw.Close()

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// The startup steps that ran inside store.Open / on the store before
	// FAZ 6C now live in internal/startup; main.go runs them in this order.
	if err := startup.MigrateLegacySavedSearches(ctx, st); err != nil {
		t.Fatal(err)
	}
	if _, err := startup.BackfillRoleCategories(ctx, st); err != nil {
		t.Fatal(err)
	}
	if _, err := startup.BackfillSalaries(ctx, st); err != nil {
		t.Fatal(err)
	}
	j, err := st.GetJob(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("role %q sen %q deadline %s salary %+v postings %d", j.RoleCategory, j.Seniority, j.DeadlineAt, j.SalaryText, len(j.Postings))
	if j.RoleCategory != "finance-accounting" || j.Seniority != "senior" || j.DeadlineAt != "2027-01-05T20:59:59Z" || len(j.Postings) != 2 {
		t.Errorf("job 1 after the upgrade: %+v", j)
	}
	views, err := st.ListSavedSearches(ctx)
	if err != nil || len(views) != 1 || views[0].Total != 1 {
		t.Errorf("saved view: %+v %v", views, err)
	}
	tr, err := st.ListTracked(ctx)
	if err != nil || len(tr) != 2 {
		t.Errorf("tracked %+v %v", tr, err)
	}
	c1, err := insights.Company(ctx, st, "acme")
	t.Logf("card %+v %v", c1, err)
	rows, _ := st.FunnelJobs(ctx)
	if f := insights.Funnel(rows); f.Totals.Applied != 1 || f.Totals.Discovered != 2 {
		t.Errorf("funnel %+v", f.Totals)
	}
	var watched, notes string
	st.DB().QueryRow(`SELECT group_concat(company_slug) FROM watched_companies`).Scan(&watched)
	st.DB().QueryRow(`SELECT group_concat(company_slug) FROM company_notes`).Scan(&notes)
	t.Log(watched, "|", notes)
	a, err := st.GetApplication(ctx, 1)
	if err != nil || a.Template != "classic" || a.Status != "applied" {
		t.Errorf("application %+v %v", a, err)
	}
}
