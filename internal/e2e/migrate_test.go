package e2e

import (
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func migrationFiles(t *testing.T) (versions []int, files map[int]string) {
	t.Helper()
	dir := filepath.Join("..", "store", "migrations")
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files = map[int]string{}
	for _, e := range ents {
		num, _, ok := strings.Cut(e.Name(), "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		files[v] = filepath.Join(dir, e.Name())
		versions = append(versions, v)
	}
	sort.Ints(versions)
	return
}

// schemaVersion reads the highest applied migration straight from the DB, so
// the migration tests observe the database state itself.
func schemaVersion(t *testing.T, st *store.Store) int {
	t.Helper()
	var v int
	if err := st.DB().QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&v); err != nil {
		t.Fatalf("schema version: %v", err)
	}
	return v
}

// A database created by the v0.3 release (migrations 0001-0003 only) holding
// real-looking rows must open with the current code, apply every later
// migration, keep its data, and open again without changes.
func TestMigrationUpgradeFromV03(t *testing.T) {
	versions, files := migrationFiles(t)
	if len(versions) < 7 {
		t.Fatalf("expected the full migration chain, got %v", versions)
	}
	path := filepath.Join(t.TempDir(), "old.db")
	raw, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	raw.SetMaxOpenConns(1)
	if _, err := raw.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')))`); err != nil {
		t.Fatal(err)
	}
	var old []int
	for _, v := range versions {
		if v > 3 {
			break
		}
		body, _ := os.ReadFile(files[v])
		if _, err := raw.Exec(string(body)); err != nil {
			t.Fatalf("migration %d: %v", v, err)
		}
		if _, err := raw.Exec(`INSERT INTO schema_migrations(version, name) VALUES (?, ?)`, v, filepath.Base(files[v])); err != nil {
			t.Fatal(err)
		}
		old = append(old, v)
	}
	if len(old) != 3 {
		t.Fatalf("v0.3 chain = %v", old)
	}
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := raw.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`INSERT INTO companies(slug,name,ats,board,country,last_success_at,etag) VALUES ('acme','Acme','lever','acme','TR','2026-11-01T10:00:00Z','"e1"')`)
	for i, st := range []string{"new", "saved", "applied", "hidden"} {
		id := strconv.Itoa(i + 1)
		mustExec(`INSERT INTO jobs(canonical_key,source,source_id,url,title,company,company_slug,city,country,remote,employment_type,
			description_text,deadline_at,first_seen_at,last_seen_at,closed,user_state,notes,match_score,match_reasons,
			role_category,extraction_status,field_src,match_status,match_hash)
			VALUES (?, 'lever', ?, ?, ?, 'Acme','acme','İstanbul','TR','onsite','internship','Go ve SQL stajyeri aranıyor','2026-12-31T20:59:59Z',
			'2026-11-01T10:00:00Z','2026-11-20T10:00:00Z',?,?,?,?,?, 'software','done','{"deadline":"user"}','ranked','h')`,
			"acme|job"+id+"|istanbul", id, "https://jobs.lever.co/acme/"+id, "Staj İlanı "+id, i%2, st, "not "+id, 80.0, `{"verdict":"ok"}`)
		mustExec(`INSERT INTO job_sources(source,company_slug,source_id,job_id,url,first_seen_at,last_seen_at,active) VALUES ('lever','acme',?,?,?,'2026-11-01T10:00:00Z','2026-11-20T10:00:00Z',1)`,
			id, i+1, "https://jobs.lever.co/acme/"+id)
		mustExec(`INSERT INTO jobs_fts(rowid,title,company,location_text,description_text) VALUES (?,?,?,?,?)`, i+1, "staj ilani "+id, "acme", "istanbul", "go ve sql stajyeri aranıyor")
	}
	mustExec(`INSERT INTO settings(key,value) VALUES ('profile.version','v1'), ('routing.bulk','{"providerId":"p1","model":"m"}')`)
	mustExec(`INSERT INTO providers(id,name,kind,preset,model) VALUES ('p1','P','openai','openai','m')`)
	mustExec(`INSERT INTO llm_cache(cache_key,task,response,created_at) VALUES ('k','extract','{}','2026-11-01T00:00:00Z')`)
	mustExec(`INSERT INTO job_queue(kind,key,payload,state,created_at,updated_at) VALUES ('extract','extract:1','{"JobID":1}','running','2026-11-01T00:00:00Z','2026-11-01T00:00:00Z')`)
	mustExec(`INSERT INTO url_state(url,source,kind,lastmod,status) VALUES ('https://youthall.com/x','youthall','job','2026-11-01','ok')`)
	mustExec(`INSERT INTO embeddings(key,model,dim,vec,created_at) VALUES ('k','bge',1,x'00000000','2026-11-01T00:00:00Z')`)
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("open with current code: %v", err)
	}
	ver := schemaVersion(t, st)
	if ver != versions[len(versions)-1] {
		t.Errorf("schema version = %d, want %d", ver, versions[len(versions)-1])
	}
	var nMig int
	st.DB().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&nMig)
	if nMig != len(versions) {
		t.Errorf("schema_migrations rows = %d, want %d", nMig, len(versions))
	}
	// Every table a later migration creates exists and is usable.
	for _, tbl := range []string{"applications", "job_tracking", "job_state_history", "notified", "saved_searches", "learning_plans", "interview_prep", "company_notes"} {
		if _, err := st.DB().Exec(`SELECT COUNT(*) FROM ` + tbl); err != nil {
			t.Errorf("table %s: %v", tbl, err)
		}
	}
	// Data survived and old rows read through the current code paths.
	list, err := st.ListJobs(ctx, model.JobFilter{States: []model.UserState{model.StateNew, model.StateSaved, model.StateApplied, model.StateHidden}}, model.Page{})
	if err != nil || list.Total != 4 {
		t.Fatalf("ListJobs: total=%d err=%v", list.Total, err)
	}
	if got, err := st.ListJobs(ctx, model.JobFilter{Query: "STAJ"}, model.Page{}); err != nil || got.Total != 3 { // hidden is excluded by default
		t.Errorf("search on the old FTS index: %d %v", got.Total, err)
	}
	j, err := st.GetJob(ctx, 3)
	if err != nil || j.UserState != model.StateApplied || j.Notes != "not 3" || j.MatchScore != 80 || j.DeadlineAt != "2026-12-31T20:59:59Z" || j.FieldSrc["deadline"] != "user" || len(j.Postings) != 1 {
		t.Errorf("job 3 after upgrade: %+v err=%v", j, err)
	}
	if v, _ := st.GetSetting(ctx, model.SettingProfileVersion); v != "v1" {
		t.Errorf("setting: %q", v)
	}
	if p, err := st.Provider(ctx, "p1"); err != nil || p.Model != "m" {
		t.Errorf("provider: %+v %v", p, err)
	}
	if _, ok, _ := st.CacheGet(ctx, "k"); !ok {
		t.Error("llm cache lost")
	}
	co, err := st.Company(ctx, "acme")
	if err != nil || co.Disabled || len(co.Keywords) != 0 {
		t.Errorf("company: %+v %v", co, err)
	}
	if n, err := st.ResetRunning(ctx); err != nil || n != 1 {
		t.Errorf("queued running item lost: %d %v", n, err)
	}
	// New features work on old rows: tracking, history, applications FK.
	if err := st.SetUserState(ctx, 3, model.StateInterview); err != nil {
		t.Fatal(err)
	}
	if h, _ := st.StateHistory(ctx, 3); len(h) != 1 || h[0].From != "applied" || h[0].To != "interview" {
		t.Errorf("history on an old job: %v", h)
	}
	if err := st.SaveTracking(ctx, 1, model.TrackingUpdate{NextAction: "x", NextActionAt: "2026-12-20T09:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if tr, err := st.ListTracked(ctx); err != nil || len(tr) != 3 { // saved, interview + new job with a next action
		t.Errorf("tracked = %d %v", len(tr), err)
	}
	st.Close()

	// Idempotent: opening again changes nothing.
	st2, err := store.Open(path)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	defer st2.Close()
	var nMig2 int
	st2.DB().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&nMig2)
	if v2 := schemaVersion(t, st2); v2 != ver || nMig2 != nMig {
		t.Errorf("reopen changed the schema: %d/%d -> %d/%d", ver, nMig, v2, nMig2)
	}
	if l, _ := st2.ListJobs(ctx, model.JobFilter{States: []model.UserState{model.StateNew, model.StateSaved, model.StateApplied, model.StateInterview, model.StateHidden}}, model.Page{}); l.Total != 4 {
		t.Errorf("rows after reopen: %d", l.Total)
	}
}

func TestMigrationsOnEmptyDBAreIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fresh.db")
	for i := 0; i < 3; i++ {
		st, err := store.Open(path)
		if err != nil {
			t.Fatalf("open #%d: %v", i, err)
		}
		st.Close()
	}
	versions, _ := migrationFiles(t)
	st, _ := store.Open(path)
	defer st.Close()
	if v := schemaVersion(t, st); v != versions[len(versions)-1] {
		t.Errorf("version %d", v)
	}
}
