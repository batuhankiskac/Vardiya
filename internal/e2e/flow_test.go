package e2e

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/apply"
	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// remotiveJSON is one aggregator job that is the same posting as the Lever
// "Product Specialist (New Grad)" of Dream Games, plus an unrelated one.
const remotiveJSON = `{"jobs":[
 {"id":9001,"url":"https://remotive.com/remote-jobs/software-dev/product-specialist-9001","title":"Product Specialist (New Grad)",
  "company_name":"Dream Games","category":"Software Development","tags":["go","backend"],"job_type":"full_time",
  "publication_date":"2026-12-10T10:00:00","candidate_required_location":"Istanbul","salary":"",
  "description":"<p>Go backend work. Internship friendly.</p>"},
 {"id":9002,"url":"https://remotive.com/remote-jobs/software-dev/go-intern-9002","title":"Go Backend Intern",
  "company_name":"Orbit Labs","category":"Software Development","tags":["go"],"job_type":"internship",
  "publication_date":"2026-12-11T10:00:00","candidate_required_location":"Worldwide","salary":"",
  "description":"<p>Remote Go internship with PostgreSQL and REST. Go is a must. Apply before 31.12.2026.</p>"}]}`

func TestMainFlowEndToEnd(t *testing.T) {
	w := newWorld(t)
	w.site.set(&w.site.remotive, remotiveJSON)

	// ---- 1. first fetch ------------------------------------------------
	prog := w.fetchAll()
	if prog.Running || prog.Failed != 0 || prog.Done != prog.Total || prog.NewJobs == 0 {
		t.Fatalf("progress: %+v", prog)
	}
	statuses, _ := w.st.SourceStatuses(ctx)
	for _, s := range statuses {
		if s.LastError != "" {
			t.Errorf("source %s: %s", s.Company.Slug, s.LastError)
		}
	}

	// ---- 2. inbox: list / filter / facets --------------------------------
	all := w.list(model.JobFilter{})
	if all.Total < 6 {
		t.Fatalf("inbox has %d jobs: %+v", all.Total, titles(all))
	}
	srcSeen := map[model.ATS]bool{}
	for _, f := range all.Facets.Sources {
		srcSeen[model.ATS(f.Value)] = true
	}
	for _, a := range []model.ATS{model.ATSGreenhouse, model.ATSLever, model.ATSRemotive} {
		if !srcSeen[a] {
			t.Errorf("source facet %s missing: %+v", a, all.Facets.Sources)
		}
	}
	// Turkish-insensitive search: İSTANBUL / istanbul / Istanbul all match.
	want := w.list(model.JobFilter{Query: "istanbul"}).Total
	if want == 0 {
		t.Fatal("search for istanbul found nothing")
	}
	for _, q := range []string{"İSTANBUL", "İstanbul", "Istanbul", "ISTANBUL"} {
		if got := w.list(model.JobFilter{Query: q}).Total; got != want {
			t.Errorf("query %q: %d results, want %d", q, got, want)
		}
	}
	if got := w.list(model.JobFilter{Types: []model.EmploymentType{model.EmploymentInternship}}).Total; got < 1 {
		t.Errorf("internship filter: %d", got)
	}
	// Facet counts ignore their own dimension.
	cityFiltered := w.list(model.JobFilter{Cities: []string{"İstanbul"}})
	if cityFiltered.Total == 0 || cityFiltered.Total >= all.Total {
		t.Errorf("city filter total = %d of %d", cityFiltered.Total, all.Total)
	}
	var allCities int
	for _, c := range cityFiltered.Facets.Cities {
		allCities += c.Count
	}
	if allCities != w.list(model.JobFilter{}).Total-countEmptyCity(all) {
		t.Errorf("city facet must ignore the city filter itself: %+v", cityFiltered.Facets.Cities)
	}

	// ---- 3. dedup across sources keeps every URL --------------------------
	ps := w.jobByTitle("Product Specialist (New Grad)")
	urls := map[string]bool{}
	for _, p := range ps.Postings {
		urls[p.URL] = true
	}
	if len(ps.Postings) != 2 || !urls["https://remotive.com/remote-jobs/software-dev/product-specialist-9001"] {
		t.Fatalf("a job on two sources must keep both postings: %+v", ps.Postings)
	}
	if n := countTitle(all, "Product Specialist (New Grad)"); n != 1 {
		t.Errorf("duplicate inbox rows for the merged job: %d", n)
	}

	// ---- 4. extraction through the queue ----------------------------------
	n, err := w.pipe.EnqueueFiltered(ctx, model.JobFilter{}, false, 500)
	if err != nil || n != all.Total {
		t.Fatalf("enqueue: %d of %d, %v", n, all.Total, err)
	}
	w.runQueue(15 * time.Second)
	for _, it := range w.list(model.JobFilter{}).Items {
		if it.ExtractionStatus != model.ExtractionDone {
			t.Errorf("%q extraction = %q", it.Title, it.ExtractionStatus)
		}
	}
	ps = w.jobByTitle("Go Backend Intern")
	if ps.DeadlineAt != "2026-12-31T20:59:59Z" || ps.FieldSrc["deadline"] != "llm" {
		t.Errorf("deadline: %q src=%v", ps.DeadlineAt, ps.FieldSrc)
	}
	if len(ps.SkillsRequired) == 0 || ps.Summary == "" || len(ps.Evidence) != 1 {
		t.Errorf("extraction fields: %+v", ps)
	}

	// User edits win over regeneration and over later fetches.
	if err := w.st.SetUserField(ctx, ps.ID, "city", "Ankara"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pipe.EnqueueExtraction(ctx, []int64{ps.ID}, true, 0); err != nil {
		t.Fatal(err)
	}
	w.runQueue(10 * time.Second)
	w.fetchAll()
	if got := w.jobByTitle("Go Backend Intern"); got.City != "Ankara" || got.FieldSrc["city"] != "user" {
		t.Errorf("user city lost: %q %v", got.City, got.FieldSrc)
	}
	if err := w.st.SetUserField(ctx, ps.ID, "city", "İstanbul"); err != nil {
		t.Fatal(err)
	}

	// ---- 5. matching: hard filter -> prefilter -> rerank ------------------
	ids := idsOf(w.list(model.JobFilter{}))
	res, err := w.match.Execute(ctx, match.RunRequest{IDs: ids})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != len(ids) || res.Ranked == 0 || res.FilteredOut == 0 || res.Failed != 0 {
		t.Fatalf("match result: %+v", res)
	}
	ranked := w.list(model.JobFilter{Sort: "match", MinScore: 1})
	if ranked.Total == 0 {
		t.Fatal("no ranked jobs")
	}
	top, _ := w.st.GetJob(ctx, ranked.Items[0].ID)
	if top.MatchStatus != model.MatchRanked || top.MatchScore <= 0 || top.MatchReasons == nil || top.MatchStale {
		t.Fatalf("top job: %+v", top)
	}
	// Hard filters ran in code: a full-time Greenhouse job from Izmir is out (profile wants İstanbul internships).
	var filtered int
	for _, it := range w.list(model.JobFilter{}).Items {
		if it.MatchStatus == model.MatchFilteredOut {
			filtered++
		}
	}
	if filtered != res.FilteredOut {
		t.Errorf("filtered rows %d vs result %d", filtered, res.FilteredOut)
	}
	// ---- 6. prepare the application package -------------------------------
	jobID := top.ID
	v, err := w.apply.Generate(ctx, jobID, "en", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.BulletViews) != 2 || v.Letter.Text == "" || v.Status != apply.StatusDraft {
		t.Fatalf("package: bullets=%d letter=%d status=%s warnings=%v", len(v.BulletViews), len(v.Letter.Text), v.Status, v.Warnings)
	}
	if j, _ := w.st.GetJob(ctx, jobID); j.UserState != model.StatePreparing {
		t.Errorf("state after generate = %s", j.UserState)
	}
	// The user's edit survives a letter regeneration.
	if _, err := w.apply.SaveCV(ctx, jobID, []apply.BulletEdit{{FactID: "exp.atolye.b1", Text: "Added pagination to a Go REST service."}, {FactID: "proj.webserv.b1", Text: "Wrote a C++98 HTTP/1.1 server."}}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.apply.Regenerate(ctx, jobID, "letter", "", nil); err != nil {
		t.Fatal(err)
	}
	v, _ = w.apply.Get(ctx, jobID)
	if v.BulletViews[0].Text != "Added pagination to a Go REST service." || !v.BulletViews[0].Edited {
		t.Fatalf("CV edit lost on letter regeneration: %+v", v.BulletViews[0])
	}
	if _, err := w.apply.SetStatus(ctx, jobID, apply.StatusReady); err != nil {
		t.Fatal(err)
	}
	if _, err := w.apply.Preview(ctx, jobID); err != nil && !strings.Contains(err.Error(), "typst") {
		t.Fatalf("preview: %v", err)
	}

	// ---- 7. mark applied -> tracker, history, deadlines ---------------------
	if _, err := w.apply.SetStatus(ctx, jobID, apply.StatusApplied); err != nil {
		t.Fatal(err)
	}
	hist, _ := w.st.StateHistory(ctx, jobID)
	var seq []string
	for _, h := range hist {
		seq = append(seq, h.To)
	}
	if strings.Join(seq, ",") != "preparing,applied" {
		t.Errorf("state history = %v", seq)
	}
	deadline := model.FormatTime(fixedNow.AddDate(0, 0, 3))
	if err := w.st.SaveTracking(ctx, jobID, model.TrackingUpdate{Notes: "n", NextAction: "Mülakat hazırlığı", NextActionAt: model.FormatTime(fixedNow.AddDate(0, 0, -1)), DeadlineAt: deadline}); err != nil {
		t.Fatal(err)
	}
	tracked, err := w.st.ListTracked(ctx)
	if err != nil || len(tracked) != 1 || tracked[0].State != model.StateApplied || tracked[0].AppliedAt == "" || tracked[0].Deadline != deadline {
		t.Fatalf("tracked = %+v %v", tracked, err)
	}
	groups := tracker.Group(tracker.Items(tracked), fixedNow)
	// Deadlines only count while the application is open; the overdue next action still shows.
	if len(groups.Overdue) != 1 || groups.Overdue[0].Kind != "action" || len(groups.Week) != 0 {
		t.Errorf("deadline groups: %+v", groups)
	}
	if err := w.st.SetUserState(ctx, jobID, model.StateInterview); err != nil {
		t.Fatal(err)
	}
	if ws, _ := w.st.WeeklySummary(ctx, model.FormatTime(fixedNow.AddDate(0, 0, -7))); ws.Applied != 1 || ws.Interviews != 1 {
		t.Errorf("weekly = %+v", ws)
	}
	// Undoing "applied" must not run after the interview move: status stays consistent.
	if j, _ := w.st.GetJob(ctx, jobID); j.UserState != model.StateInterview {
		t.Errorf("state = %s", j.UserState)
	}

	// ---- 8. closed-job logic -----------------------------------------------
	// Lever drops everything: jobs only on Lever close; the merged one stays
	// open because Remotive still lists it; the tracked job is never lost.
	w.site.set(&w.site.lever, "[]")
	w.fetchAll()
	ps = w.jobByTitle("Product Specialist (New Grad)")
	if ps.Closed {
		t.Error("a job still listed by Remotive must stay open")
	}
	var activeURLs int
	for _, p := range ps.Postings {
		if p.Active {
			activeURLs++
		}
	}
	if len(ps.Postings) != 2 || activeURLs != 1 {
		t.Errorf("postings after lever drop: %+v", ps.Postings)
	}
	if ai := w.jobByTitle("AI Content Producer"); !ai.Closed {
		t.Error("a job gone from its only board must be closed")
	}
	if open := w.list(model.JobFilter{HideClosed: true}); open.Total >= w.list(model.JobFilter{}).Total {
		t.Error("HideClosed hides nothing")
	}
	if got, _ := w.st.GetJob(ctx, jobID); got.UserState != model.StateInterview {
		t.Errorf("a refetch must not touch user_state: %s", got.UserState)
	}

	// ---- 9. backup export / import round trip -------------------------------
	checkBackupRoundTrip(t, w, jobID)
}

func checkBackupRoundTrip(t *testing.T, w *world, jobID int64) {
	t.Helper()
	// Application files exist on disk, so they go into the archive.
	if _, _, err := w.apply.WriteFiles(ctx, jobID); err != nil {
		if !strings.Contains(err.Error(), "typst") {
			t.Fatalf("WriteFiles: %v", err)
		}
		_ = os.MkdirAll(filepath.Join(w.dir, "applications", "x"), 0o755)
		_ = os.WriteFile(filepath.Join(w.dir, "applications", "x", "on-yazi.txt"), []byte("letter"), 0o644)
	}
	_ = w.st.SetSetting(ctx, "some.setting", "kept")
	dest := filepath.Join(t.TempDir(), "backup.zip")
	m, err := backup.Export(ctx, w.st.DB(), w.dir, "test", dest)
	if err != nil {
		t.Fatal(err)
	}
	if m.Jobs == 0 || !m.HasProfile || m.Applications == 0 {
		t.Fatalf("manifest %+v", m)
	}
	// No API key anywhere in the archive: not in the DB snapshot, not in files.
	zr, err := zip.OpenReader(dest)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		if bytes.Contains(b, []byte("sk-test-SECRET-KEY-123")) {
			t.Errorf("API key leaked into %s", f.Name)
		}
	}
	zr.Close()

	// Import into a fresh data dir and compare.
	dir2 := t.TempDir()
	if _, err := backup.StageImport(dest, dir2); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.ApplyPending(dir2); err != nil {
		t.Fatal(err)
	}
	st2, err := store.Open(filepath.Join(dir2, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	orig, _ := w.st.GetJob(ctx, jobID)
	got, err := st2.GetJob(ctx, jobID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != orig.Title || got.UserState != model.StateInterview || got.DeadlineAt != orig.DeadlineAt || got.MatchScore != orig.MatchScore {
		t.Errorf("restored job differs:\n%+v\n%+v", got, orig)
	}
	if h, _ := st2.StateHistory(ctx, jobID); len(h) != 3 {
		t.Errorf("restored history = %v", h)
	}
	if v, _ := st2.GetSetting(ctx, "some.setting"); v != "kept" {
		t.Errorf("setting lost: %q", v)
	}
	if _, err := os.Stat(filepath.Join(dir2, "profile.yaml")); err != nil {
		t.Errorf("profile not restored: %v", err)
	}
	// The restored copy keeps working: a fetch against it needs no migration.
	if v, _ := st2.SchemaVersion(ctx); v == 0 {
		t.Error("schema version missing")
	}
	_ = pipeline.KindExtract
}

func titles(l model.JobList) []string {
	var out []string
	for _, i := range l.Items {
		out = append(out, i.Title)
	}
	return out
}

func idsOf(l model.JobList) []int64 {
	var out []int64
	for _, i := range l.Items {
		out = append(out, i.ID)
	}
	return out
}

func countTitle(l model.JobList, title string) int {
	n := 0
	for _, i := range l.Items {
		if i.Title == title {
			n++
		}
	}
	return n
}

func countEmptyCity(l model.JobList) int {
	n := 0
	for _, i := range l.Items {
		if i.City == "" {
			n++
		}
	}
	return n
}
