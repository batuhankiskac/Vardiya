package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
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
