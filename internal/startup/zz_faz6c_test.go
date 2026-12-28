package startup

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Tests moved here from internal/store in FAZ 6C: they exercise the startup
// flows (backfills, legacy saved-search rewrite), which live in this package
// now that the store serves plain data access only. runStartupSteps mirrors
// the sequence main.go runs after store.Open.

func runStartupSteps(ctx context.Context, st *store.Store) {
	_ = MigrateLegacySavedSearches(ctx, st)
	_, _ = BackfillRoleCategories(ctx, st)
	_, _ = BackfillSalaries(ctx, st)
}

func startupOpen(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// startupJob mirrors the old store test job builder: one lever posting.
func startupJob(company, title, city, id string) model.Job {
	return model.Job{
		CanonicalKey: company + "|" + title + "|" + city, Source: model.ATSLever, SourceID: id,
		URL: "https://x/" + id, Title: title, Company: company, CompanySlug: company, City: city,
		Remote: model.RemoteOnsite, EmploymentType: model.EmploymentInternship,
		DescriptionText: "Go ve React bilen " + title,
		Postings:        []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x/" + id}},
	}
}

// migSQL returns the SQL of one migration by version.
func migSQL(t *testing.T, version int) string {
	t.Helper()
	migs, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migs {
		if m.Version == version {
			return m.SQL
		}
	}
	t.Fatalf("migration %d not found", version)
	return ""
}

// Moved from store TestRoleFilterAndBackfill (backfill half): unclassified
// and legacy-category jobs are re-guessed from their titles at startup.
func TestRoleBackfill(t *testing.T) {
	ctx := context.Background()
	s := startupOpen(t)
	a := startupJob("acme", "Backend Intern", "Ankara", "a")
	a.RoleCategory = "software"
	b := startupJob("acme", "Marketing Intern", "Ankara", "b")
	b.RoleCategory = "business"
	c := startupJob("acme", "Veri Analisti", "Ankara", "c") // no category yet
	if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{a, b, c}); err != nil {
		t.Fatal(err)
	}
	// c (unclassified) and b (legacy "business") are re-guessed.
	n, err := BackfillRoleCategories(ctx, s)
	if err != nil || n != 2 {
		t.Fatalf("backfill = %d %v", n, err)
	}
	if j, _ := s.GetJob(ctx, 2); j.RoleCategory != "sales-marketing" {
		t.Errorf("legacy business job = %q", j.RoleCategory)
	}
	if j, _ := s.GetJob(ctx, 3); j.RoleCategory != "data" {
		t.Errorf("unclassified job = %q", j.RoleCategory)
	}
	if n, _ := BackfillRoleCategories(ctx, s); n != 0 {
		t.Errorf("backfill is not idempotent: %d", n)
	}
}

// Moved from store TestMigration1101MatchesRolesAll: migration 1101
// hard-codes roles.All in SQL; keep them equal.
func TestMigration1101MatchesRolesAll(t *testing.T) {
	body := migSQL(t, 1101)
	for _, c := range roles.All {
		if !strings.Contains(body, "'"+c+"'") {
			t.Errorf("migration 1101 misses %q", c)
		}
	}
}

// Moved from store TestMigration1101ResetsLegacyRoles: the SQL migration
// resets legacy values and the startup backfill re-guesses them.
func TestMigration1101ResetsLegacyRoles(t *testing.T) {
	ctx := context.Background()
	s := startupOpen(t)
	j := startupJob("acme", "Muhasebe Uzmanı", "Ankara", "x")
	j.RoleCategory = "business"
	j.Seniority = "staff"
	if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().ExecContext(ctx, `UPDATE jobs SET field_src = '{"role_category":"llm","city":"user"}'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().ExecContext(ctx, migSQL(t, 1101)); err != nil {
		t.Fatal(err)
	}
	var role, sen, src string
	s.DB().QueryRowContext(ctx, `SELECT role_category, seniority, field_src FROM jobs`).Scan(&role, &sen, &src)
	if role != "" || sen != "senior" || strings.Contains(src, "role_category") || !strings.Contains(src, "city") {
		t.Fatalf("after 1101: role %q seniority %q src %s", role, sen, src)
	}
	if n, _ := BackfillRoleCategories(ctx, s); n != 1 {
		t.Fatalf("backfill = %d", n)
	}
	s.DB().QueryRowContext(ctx, `SELECT role_category FROM jobs`).Scan(&role)
	if role != "finance-accounting" {
		t.Fatalf("re-guessed role = %q", role)
	}
}

// Moved from store TestSavedSearchLegacyBusinessMigrated: stored views naming
// the legacy "business" category are rewritten at startup, and a filter sent
// with it still works.
func TestSavedSearchLegacyBusinessMigrated(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().ExecContext(ctx, `INSERT INTO saved_searches(name, filter, created_at, last_viewed_at, sort)
		VALUES ('eski', '{"roleCategories":["software","business"],"cities":["Ankara"]}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', 0)`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := MigrateLegacySavedSearches(ctx, s); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := s.DB().QueryRowContext(ctx, `SELECT filter FROM saved_searches`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListSavedSearches(ctx)
	got := list[0].Filter.RoleCategories
	want := []string{"software", "finance-accounting", "sales-marketing", "hr-admin", "operations-logistics", "customer-service", "legal"}
	if strings.Contains(raw, `"business"`) || strings.Join(got, ",") != strings.Join(want, ",") || list[0].Filter.Cities[0] != "Ankara" {
		t.Fatalf("raw %s, roles %v", raw, got)
	}
}

// Moved from store TestSalaryParsedOnUpsertAndBackfill (backfill half): the
// startup backfill parses pay texts that have no structured amount yet,
// idempotently. (The upsert half is store.TestSalaryWrittenOnUpsert; the
// parse itself is internal/salary's and collect's test.)
func TestSalaryBackfill(t *testing.T) {
	ctx := context.Background()
	s := startupOpen(t)
	a := startupJob("acme", "Muhasebe Uzmanı", "Ankara", "a")
	a.SalaryText = "35.000 - 45.000 TL net"
	b := startupJob("acme", "Kasiyer", "Ankara", "b")
	b.SalaryText = "Maaş + prim"
	if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{a, b}); err != nil {
		t.Fatal(err)
	}
	// Simulate rows from before the migration: text but no numbers.
	if _, err := s.DB().ExecContext(ctx, `UPDATE jobs SET salary_min = NULL, salary_max = NULL, salary_currency = '', salary_period = '', salary_net = NULL`); err != nil {
		t.Fatal(err)
	}
	n, err := BackfillSalaries(ctx, s)
	if err != nil || n != 1 {
		t.Fatalf("backfill = %d %v", n, err)
	}
	if n, _ := BackfillSalaries(ctx, s); n != 0 {
		t.Errorf("backfill repeats work: %d", n)
	}
	ja, _ := s.GetJob(ctx, 1)
	if ja.SalaryMin == nil || *ja.SalaryMin != 35000 || *ja.SalaryMax != 45000 || ja.SalaryCurrency != "TRY" || ja.SalaryPeriod != "month" || ja.SalaryNet == nil || !*ja.SalaryNet {
		t.Errorf("backfilled: %+v", ja)
	}
	if jb, _ := s.GetJob(ctx, 2); jb.SalaryMin != nil || jb.SalaryText != "Maaş + prim" {
		t.Errorf("unreadable text must stay text only: %+v", jb)
	}
	rows, err := s.SalaryRows(ctx)
	if err != nil || len(rows) != 1 || rows[1].Max != 45000 || rows[1].Net == nil || !*rows[1].Net {
		t.Errorf("salary rows = %+v %v", rows, err)
	}
}

// Moved from store TestBughuntR13AOldAmountsStay: amounts parsed by an older
// version are parsed again by the startup backfill after a salary_again
// migration reset them.
func TestBughuntR13AOldAmountsStay(t *testing.T) {
	ctx := context.Background()
	st := startupOpen(t)
	j := startupJob("manual-acme", "Cook", "İzmir", "1")
	j.Source = model.ATSManual
	j.CanonicalKey = "acme|cook|izmir"
	st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{j})
	// The patch carries what the caller parsed (FAZ 6C): 52 500 EUR a year.
	amount := 52500.0
	if err := st.ApplyExtraction(ctx, 1, store.Patch{SalaryText: "52 500 EUR per year", SalaryMin: &amount, SalaryMax: &amount, SalaryCurrency: "EUR", SalaryPeriod: "year"}, "2026-12-10T01:00:00Z"); err != nil {
		t.Fatal(err)
	}
	// what the parser of round 11 stored for this text
	if _, err := st.DB().Exec(`UPDATE jobs SET salary_min = 52, salary_max = 500`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(migSQL(t, 1233)); err != nil {
		t.Fatal(err)
	}
	if _, err := BackfillSalaries(ctx, st); err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetJob(ctx, 1)
	if got.SalaryMin == nil || *got.SalaryMin != 52500 {
		t.Errorf("%q shown as %v to %v", got.SalaryText, got.SalaryMin, got.SalaryMax)
	}
}

// r17bCut builds a database holding only the migrations up to version cut.
func r17bCut(t *testing.T, cut int) (string, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vardiya.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	migs, err := store.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	r17bExec(t, db, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL DEFAULT '')`)
	for _, m := range migs {
		if m.Version <= cut {
			r17bExec(t, db, m.SQL)
			r17bExec(t, db, fmt.Sprintf(`INSERT INTO schema_migrations(version, name) VALUES (%d, '%s')`, m.Version, m.Name))
		}
	}
	return path, db
}

func r17bExec(t *testing.T, db *sql.DB, qs ...string) {
	t.Helper()
	for _, q := range qs {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// r17bDump returns "table|rowid|column" -> value of every ordinary table.
func r17bDump(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	out := map[string]string{}
	var tables []string
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'jobs_fts%' AND name NOT LIKE 'sqlite_%' AND name <> 'schema_migrations'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		rows.Scan(&n)
		tables = append(tables, n)
	}
	rows.Close()
	for _, tb := range tables {
		rows, err := db.Query(`SELECT rowid AS rid_, * FROM ` + tb)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptr := make([]any, len(cols))
			for i := range vals {
				ptr[i] = &vals[i]
			}
			rows.Scan(ptr...)
			for i := 1; i < len(cols); i++ {
				out[fmt.Sprintf("%s|%v|%s", tb, vals[0], cols[i])] = fmt.Sprint(vals[i])
			}
		}
		rows.Close()
	}
	return out
}

func r17bDiff(a, b map[string]string) []string {
	var d []string
	for k, v := range a {
		if w, ok := b[k]; !ok {
			d = append(d, "- "+k+" = "+v)
		} else if w != v {
			d = append(d, "~ "+k+": "+v+" -> "+w)
		}
	}
	sort.Strings(d)
	return d
}

var r17bRows = []struct {
	from int
	sql  string
}{
	{1, `INSERT INTO companies(slug,name,ats,board,etag) VALUES ('acme-corp','Acme Corp','greenhouse','acme','"e"'),('kariyer','Kariyer.net','kariyer','feed','')`},
	{1, `INSERT INTO jobs(id,canonical_key,source,source_id,url,title,company,company_slug,city,first_seen_at,last_seen_at,user_state,notes,closed,deadline_at,salary_text,seniority) VALUES
	 (1,'acme corp|c++ dev|izmir','greenhouse','1','u1','Dev','Acme Corp','acme-corp','İzmir','2026-10-01T00:00:00Z','2026-11-01T00:00:00Z','applied','my note',1,'2026-12-31T20:59:59Z','TRY 50.000 - 60.000 / ay','senior'),
	 (2,'beta|asci|izmir','kariyer','2','u2','Aşçı','Beta AŞ','kariyer','İzmir','2026-10-01T00:00:00Z','2026-11-01T00:00:00Z','saved','',0,'','',''),
	 (3,'beta|asci|','kariyer','3','u3','Aşçı','Beta AŞ','kariyer','','2026-10-01T00:00:00Z','2026-11-01T00:00:00Z','new','',0,'','',''),
	 (4,'gama|x|','manual','4','u4','X','Gama','manual-gama','','2026-10-01T00:00:00Z','2026-11-01T00:00:00Z','interview','n4',0,'','','')`},
	{1, `INSERT INTO job_sources(source,company_slug,source_id,job_id,url,first_seen_at,last_seen_at) VALUES ('greenhouse','acme-corp','1',1,'u1','a','a'),('kariyer','kariyer','2',2,'u2','a','a'),('kariyer','kariyer','3',3,'u3','a','a')`},
	{2, `INSERT INTO settings VALUES ('ui.language','en'),('routing.bulk','{"providerId":"p","model":"m"}'),('data.auto_backup_hours','24')`},
	{2, `INSERT INTO providers(id,name,kind,preset) VALUES ('p','P','openai','openai')`},
	{2, `UPDATE jobs SET role_category = 'software', field_src = '{"role_category":"user","deadline":"user"}', summary = 's', extraction_status = 'done' WHERE id = 1`},
	{3, `UPDATE jobs SET match_status = 'ranked', match_score = 81 WHERE id = 1`},
	{4, `INSERT INTO applications(job_id,status,selection,bullets,letter,answers,pdf_path,created_at,updated_at) VALUES (1,'applied','{"a":1}','["b"]','{"l":1}','["q"]','/x.pdf','a','b')`},
	{101, `INSERT INTO job_tracking VALUES (1,'call','2026-12-24T09:00:00Z','Ayşe','2026-12-30T20:59:59Z','a')`},
	{101, `INSERT INTO job_state_history(job_id,from_state,to_state,at) VALUES (1,'new','saved','a'),(1,'saved','applied','b')`},
	{201, `INSERT INTO companies(slug,name,ats,board,user_added,keywords,queries,disabled) VALUES ('u-foo','Foo','lever','foo',1,'cook
chef','q1',1)`},
	{201, `UPDATE companies SET keywords = 'aşçı', disabled = 1 WHERE slug = 'kariyer'`},
	{301, `INSERT INTO saved_searches(name,filter,created_at,last_viewed_at,sort) VALUES ('Mine','{"query":"aşçı","companies":["acme-corp"],"roleCategories":["software"]}','a','2026-11-01T00:00:00Z',0),('Old','{"roleCategories":["business"]}','a','b',1)`},
	{530, `INSERT INTO learning_plans VALUES ('go','Go','{"p":1}','["t1"]',1,'v','a','b')`},
	{530, `INSERT INTO interview_prep(job_id, data, profile_version, created_at, updated_at) VALUES (4,'{"q":[1]}','v','a','b')`},
	{530, `INSERT INTO company_notes VALUES ('acme-corp','acme notes','2026-11-01T00:00:00Z')`},
	{530, `INSERT INTO company_notes VALUES ('manual-gama','gama notes','2026-11-01T00:00:00Z')`},
	{601, `INSERT INTO job_merges(job_id, into_id, merged_at) VALUES (3,2,'a')`},
	{701, `INSERT INTO programs(id,key,company,name,type,source,notes,created_at) VALUES (1,'user-x','X','Y','summer_internship','user','pn','a')`},
	{701, `INSERT INTO program_windows VALUES (1,2027,'2027-01-01','2027-02-01','verified','user')`},
	{701, `INSERT INTO program_tracking(program_id,lead_days,tracked_at) VALUES (1,21,'a')`},
	{801, `INSERT INTO autopilot_usage VALUES ('2026-12-21','extract',7)`},
	{801, `INSERT INTO autopilot_jobs(job_id,stage,discovered_at,updated_at,notified_at) VALUES (2,'ranked','a','b','c')`},
	{1001, `INSERT INTO email_responses(message_id,job_id,kind,applied_state,new_state,created_at) VALUES ('<m>',4,'interview','applied','interview','a')`},
	{1002, `INSERT INTO watched_companies VALUES ('acme-corp','Acme Corp','a')`},
	{1002, `INSERT INTO watched_companies VALUES ('kariyer','Beta AŞ','a')`},
	{1003, `UPDATE applications SET profile_variant = 'chef' WHERE job_id = 1`},
}

// Every cut point: what the user entered survives the upgrade, a second open changes nothing.
func TestBughuntR17BUpgradeFromEveryVersion(t *testing.T) {
	migs, _ := store.Migrations()
	allowed := []string{"company_notes|", "watched_companies|", "|etag", "saved_searches|2|filter"}
	for _, m := range migs {
		t.Run(m.Name, func(t *testing.T) {
			path, db := r17bCut(t, m.Version)
			for _, r := range r17bRows {
				if r.from <= m.Version {
					r17bExec(t, db, r.sql)
				}
			}
			before := r17bDump(t, db)
			db.Close()
			ctx := context.Background()
			st, err := store.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			runStartupSteps(ctx, st)
			after := r17bDump(t, st.DB())
			for _, d := range r17bDiff(before, after) {
				ok := strings.Contains(d, "|role_category:  ->") || strings.Contains(d, "|salary_") && (strings.Contains(d, ": <nil> ->") || strings.Contains(d, ":  ->")) // derived
				for _, a := range allowed {
					ok = ok || strings.Contains(d, a)
				}
				if !ok {
					t.Error(d)
				}
			}
			if m.Version >= 530 && m.Version < 1231 {
				for id, want := range map[int64]string{1: "acme notes", 4: "gama notes"} {
					j, _ := st.GetJob(ctx, id)
					if n, _ := st.CompanyNotes(ctx, j.EmployerSlug); n != want {
						t.Errorf("notes of %s: %q", j.Company, n)
					}
				}
			}
			if m.Version >= 1002 && m.Version < 1231 {
				for _, id := range []int64{1, 2} {
					j, _ := st.GetJob(ctx, id)
					if w, _ := st.IsWatchedCompany(ctx, j.EmployerSlug); !w {
						t.Errorf("%s no longer watched", j.Company)
					}
				}
			}
			st.Close()
			st, err = store.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			runStartupSteps(ctx, st)
			again := r17bDump(t, st.DB())
			if d := append(r17bDiff(after, again), r17bDiff(again, after)...); len(d) > 0 {
				t.Errorf("second open: %v", d)
			}
		})
	}
}
