package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// r17bCut builds a database holding only the migrations up to version cut.
func r17bCut(t *testing.T, cut int) (string, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vardiya.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	migs, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	r17bExec(t, db, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL DEFAULT '')`)
	for _, m := range migs {
		if m.version <= cut {
			r17bExec(t, db, m.sql)
			r17bExec(t, db, fmt.Sprintf(`INSERT INTO schema_migrations(version, name) VALUES (%d, '%s')`, m.version, m.name))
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
	{530, `INSERT INTO interview_prep VALUES (4,'{"q":[1]}','v','a','b')`},
	{530, `INSERT INTO company_notes VALUES ('acme-corp','acme notes','2026-11-01T00:00:00Z')`},
	{530, `INSERT INTO company_notes VALUES ('manual-gama','gama notes','2026-11-01T00:00:00Z')`},
	{601, `INSERT INTO job_merges VALUES (3,2,'a')`},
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
	migs, _ := loadMigrations()
	allowed := []string{"company_notes|", "watched_companies|", "|etag", "saved_searches|2|filter"}
	for _, m := range migs {
		t.Run(m.name, func(t *testing.T) {
			path, db := r17bCut(t, m.version)
			for _, r := range r17bRows {
				if r.from <= m.version {
					r17bExec(t, db, r.sql)
				}
			}
			before := r17bDump(t, db)
			db.Close()
			ctx := context.Background()
			st, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			st.BackfillRoleCategory(ctx)
			st.BackfillSalary(ctx)
			after := r17bDump(t, st.db)
			for _, d := range r17bDiff(before, after) {
				ok := strings.Contains(d, "|role_category:  ->") || strings.Contains(d, "|salary_") && (strings.Contains(d, ": <nil> ->") || strings.Contains(d, ":  ->")) // derived
				for _, a := range allowed {
					ok = ok || strings.Contains(d, a)
				}
				if !ok {
					t.Error(d)
				}
			}
			if m.version >= 530 && m.version < 1231 {
				for id, want := range map[int64]string{1: "acme notes", 4: "gama notes"} {
					j, _ := st.GetJob(ctx, id)
					if n, _ := st.CompanyNotes(ctx, j.EmployerSlug); n != want {
						t.Errorf("notes of %s: %q", j.Company, n)
					}
				}
			}
			if m.version >= 1002 && m.version < 1231 {
				for _, id := range []int64{1, 2} {
					j, _ := st.GetJob(ctx, id)
					if w, _ := st.IsWatchedCompany(ctx, j.EmployerSlug); !w {
						t.Errorf("%s no longer watched", j.Company)
					}
				}
			}
			st.Close()
			st, err = Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			st.BackfillRoleCategory(ctx)
			st.BackfillSalary(ctx)
			again := r17bDump(t, st.db)
			if d := append(r17bDiff(after, again), r17bDiff(again, after)...); len(d) > 0 {
				t.Errorf("second open: %v", d)
			}
		})
	}
}

// Notes on "NESTLÉ" (stored as "nestlé" before the fold change) and "Nestlé".
func TestBughuntR17BAccentNotesCollision(t *testing.T) {
	path, db := r17bCut(t, 1233)
	r17bExec(t, db, `INSERT INTO company_notes VALUES ('nestle','first call done','2026-12-01T00:00:00Z'),('nestlé','interview on Monday','2026-12-20T00:00:00Z')`)
	db.Close()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if n, _ := st.CompanyNotes(context.Background(), EmployerSlug("NESTLÉ")); !strings.Contains(n, "interview on Monday") || !strings.Contains(n, "first call done") {
		t.Errorf("notes of NESTLÉ after the upgrade: %q", n)
	}
}

// Jobs of "L'ORÉAL" stored by v0.9.0, whose key kept the capital É ("l oréal").
// The next fetch after the upgrade must keep them, with state and notes.
func r17bAccentUpgrade(t *testing.T, keyA, nameA string) {
	ctx := context.Background()
	path, db := r17bCut(t, 1211)
	r17bExec(t, db, `INSERT INTO companies(slug,name,ats,board) VALUES ('kariyer','Kariyer.net','kariyer','feed'),('secretcv','SecretCV','secretcv','feed')`)
	ids := map[string]int{}
	for i, r := range [][4]string{{"kariyer", "A1", keyA, nameA}, {"secretcv", "B1", "l oréal|satis uzmani|izmir", "L'ORÉAL"}} {
		if ids[r[2]] == 0 {
			ids[r[2]] = i + 1
			if _, err := db.Exec(`INSERT INTO jobs(id,canonical_key,source,source_id,url,title,company,company_slug,city,first_seen_at,last_seen_at) VALUES (?,?,?,?,'u','Satış Uzmanı',?,?,'İzmir','2026-12-01T00:00:00Z','2026-12-10T00:00:00Z')`,
				i+1, r[2], r[0], r[1], r[3], r[0]); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.Exec(`INSERT INTO job_sources(source,company_slug,source_id,job_id,url,first_seen_at,last_seen_at) VALUES (?,?,?,?,'u','2026-12-01T00:00:00Z','2026-12-10T00:00:00Z')`, r[0], r[0], r[1], ids[r[2]]); err != nil {
			t.Fatal(err)
		}
	}
	applied := int64(ids["l oréal|satis uzmani|izmir"])
	if _, err := db.Exec(`UPDATE jobs SET user_state = 'applied', notes = 'sent CV' WHERE id = ?`, applied); err != nil {
		t.Fatal(err)
	}
	db.Close()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	key := textnorm.Key("L'ORÉAL") + "|satis uzmani|izmir"
	for _, s := range []struct {
		ats      model.ATS
		id, name string
	}{{model.ATSKariyer, "A1", nameA}, {model.ATSSecretCV, "B1", "L'ORÉAL"}} {
		j := model.Job{CanonicalKey: key, Source: s.ats, SourceID: s.id, URL: "u", Title: "Satış Uzmanı", Company: s.name, CompanySlug: string(s.ats), City: "İzmir"}
		if _, _, err := st.UpsertJobs(ctx, "2026-12-22T00:00:00Z", []model.Job{j}); err != nil {
			t.Fatal(err)
		}
	}
	rows, _ := st.db.Query(`SELECT id, canonical_key, user_state, notes, closed, (SELECT COUNT(*) FROM job_sources s WHERE s.job_id = j.id) FROM jobs j`)
	defer rows.Close()
	for rows.Next() {
		var id int64
		var k, state, notes string
		var closed, n int
		rows.Scan(&id, &k, &state, &notes, &closed, &n)
		t.Logf("job %d key %q state %s notes %q closed %d postings %d", id, k, state, notes, closed, n)
		if id == applied && (closed == 1 || n == 0) {
			t.Errorf("the applied job %d was closed although its posting is online; the posting belongs to another job now", id)
		}
	}
}

func TestBughuntR17BAccentKeyTwoSources(t *testing.T) {
	r17bAccentUpgrade(t, "l oréal|satis uzmani|izmir", "L'ORÉAL")
}

func TestBughuntR17BAccentKeyTwoSpellings(t *testing.T) {
	r17bAccentUpgrade(t, "l oreal|satis uzmani|izmir", "L'Oréal")
}

// One C++ job found on two platforms whose titles differ in case, stored by v0.9.0 as "c developer".
func TestBughuntR17BSignedKeyTwoSources(t *testing.T) {
	ctx := context.Background()
	path, db := r17bCut(t, 1211)
	r17bExec(t, db, `INSERT INTO companies(slug,name,ats,board) VALUES ('kariyer','Kariyer.net','kariyer','feed'),('secretcv','SecretCV','secretcv','feed')`,
		`INSERT INTO jobs(id,canonical_key,source,source_id,url,title,company,company_slug,city,first_seen_at,last_seen_at,user_state,notes) VALUES
		 (1,'acme|c developer|izmir','secretcv','B1','u','C++ DEVELOPER','Acme','kariyer','İzmir','2026-12-01T00:00:00Z','2026-12-10T00:00:00Z','applied','sent CV')`,
		`INSERT INTO job_sources(source,company_slug,source_id,job_id,url,first_seen_at,last_seen_at) VALUES
		 ('kariyer','kariyer','A1',1,'u','2026-12-01T00:00:00Z','2026-12-10T00:00:00Z'),('secretcv','secretcv','B1',1,'u','2026-12-01T00:00:00Z','2026-12-10T00:00:00Z')`)
	db.Close()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, s := range [][3]string{{"kariyer", "A1", "C++ Developer"}, {"secretcv", "B1", "C++ DEVELOPER"}} {
		j := model.Job{CanonicalKey: "acme|" + textnorm.SignedKey(s[2]) + "|izmir", Source: model.ATS(s[0]), SourceID: s[1], URL: "u", Title: s[2], Company: "Acme", CompanySlug: s[0], City: "İzmir"}
		if _, _, err := st.UpsertJobs(ctx, "2026-12-22T00:00:00Z", []model.Job{j}); err != nil {
			t.Fatal(err)
		}
	}
	if j, err := st.GetJob(ctx, 1); err != nil || j.Closed || len(j.Postings) == 0 {
		t.Errorf("applied job: closed %v, %d postings, %v", j.Closed, len(j.Postings), err)
	}
}
