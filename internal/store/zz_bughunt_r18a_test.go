package store

import (
	"context"
	"database/sql"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

const r18aOld, r18aNew = "l oréal|satis uzmani|izmir", "l oreal|satis uzmani|izmir"

// r18aUp stores jobs 1.. with the given keys, states and closed flags in a
// 1234 database, runs more SQL and upgrades it.
func r18aUp(t *testing.T, rows [][3]string, more ...string) *Store {
	t.Helper()
	path, db := r17bCut(t, 1234)
	r17bExec(t, db, `INSERT INTO companies(slug,name,ats,board) VALUES ('kariyer','Kariyer.net','kariyer','feed')`)
	for i, r := range rows {
		if _, err := db.Exec(`INSERT INTO jobs(id,canonical_key,source,source_id,url,title,company,company_slug,city,first_seen_at,last_seen_at,user_state,closed)
			VALUES (?,?,'kariyer',?,'u','Satış Uzmanı','L''Oréal','kariyer','İzmir','2026-12-01T00:00:00Z','2026-12-10T00:00:00Z',?,?)`, i+1, r[0], i+1, r[1], r[2]); err != nil {
			t.Fatal(err)
		}
		if r[2] == "0" {
			if _, err := db.Exec(`INSERT INTO job_sources(source,company_slug,source_id,job_id,url,first_seen_at,last_seen_at) VALUES ('kariyer','kariyer',?,?,'u','2026-12-01T00:00:00Z','2026-12-10T00:00:00Z')`, i+1, i+1); err != nil {
				t.Fatal(err)
			}
		}
	}
	r17bExec(t, db, more...)
	db.Close()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	r18aDump(t, st.db)
	var n int
	st.db.QueryRow(`SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&n)
	if n > 0 {
		t.Errorf("%d foreign key violations", n)
	}
	return st
}

func r18aDump(t *testing.T, db *sql.DB) {
	rows, _ := db.Query(`SELECT id, canonical_key, user_state, closed, notes, (SELECT COUNT(*) FROM job_sources s WHERE s.job_id=j.id), COALESCE((SELECT into_id FROM job_merges WHERE job_id=j.id),0) FROM jobs j`)
	defer rows.Close()
	for rows.Next() {
		var id, c, n, m int
		var k, s, no string
		rows.Scan(&id, &k, &s, &c, &no, &n, &m)
		t.Logf("job %d %q %s closed=%d notes=%q postings=%d mergedInto=%d", id, k, s, c, no, n, m)
	}
}

// Migration 1235 takes a "new" row for one never touched. It may carry notes,
// a deadline or an application: MergeJobs refuses to hide such a row.
func TestBughuntR18AMigrationClosesJobWithUserWork(t *testing.T) {
	for name, q := range map[string]string{
		"notes":       `UPDATE jobs SET notes = 'call Monday' WHERE id = 2`,
		"deadline":    `INSERT INTO job_tracking(job_id,deadline_at,updated_at) VALUES (2,'2026-12-30T00:00:00Z','x')`,
		"application": `INSERT INTO applications(job_id,created_at,updated_at) VALUES (2,'x','x')`,
	} {
		t.Run(name, func(t *testing.T) {
			st := r18aUp(t, [][3]string{{r18aOld, "saved", "1"}, {r18aNew, "new", "0"}}, q)
			j, err := st.GetJob(context.Background(), 2)
			if err != nil {
				t.Fatal(err)
			}
			if j.Closed || len(j.Postings) == 0 {
				t.Errorf("job 2 with %s: closed %v, %d postings", name, j.Closed, len(j.Postings))
			}
		})
	}
}

// The user merged the starred copy into the other and took the star off the
// kept job: the migration then prefers the copy, which no list shows.
func TestBughuntR18AMigrationKeepsMergedCopy(t *testing.T) {
	st := r18aUp(t, [][3]string{{r18aOld, "saved", "0"}, {r18aNew, "new", "0"}}, `INSERT INTO job_merges(job_id, into_id, merged_at) VALUES (1,2,'x')`)
	var n int
	st.db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE closed = 0 AND id NOT IN (SELECT job_id FROM job_merges)`).Scan(&n)
	if n == 0 {
		t.Error("the job is online but no list shows it")
	}
	r18aFetch(t, st)
	st.db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE closed = 0 AND id NOT IN (SELECT job_id FROM job_merges)`).Scan(&n)
	t.Logf("after a fetch: %d visible", n)
	r18aDump(t, st.db)
}

func r18aFetch(t *testing.T, st *Store) {
	for _, id := range []string{"1", "2"} {
		j := model.Job{CanonicalKey: textnorm.Key("L'ORÉAL") + "|satis uzmani|izmir", Source: model.ATSKariyer, SourceID: id, URL: "u", Title: "Satış Uzmanı", Company: "L'Oréal", CompanySlug: "kariyer", City: "İzmir"}
		if _, _, err := st.UpsertJobs(context.Background(), "2026-12-22T00:00:00Z", []model.Job{j}); err != nil {
			t.Fatal(err)
		}
	}
}

// Two accented spellings and the plain one, saved and applied.
func TestBughuntR18AMigrationSeveralRows(t *testing.T) {
	const old2 = "l oreal|satis uzmani|izmir"
	for _, rows := range [][][3]string{
		{{"é|é|x", "saved", "1"}, {"é|e|x", "applied", "1"}, {"e|e|x", "new", "0"}},
		{{"é|é|x", "new", "0"}, {"é|e|x", "applied", "0"}},
		{{r18aOld, "saved", "0"}, {old2, "applied", "0"}},
		{{r18aOld, "applied", "0"}, {old2, "saved", "0"}},
		{{r18aOld, "hidden", "0"}, {old2, "new", "0"}},
	} {
		t.Logf("in %v", rows)
		r18aUp(t, rows)
	}
}

// Both rows were touched: the star on the plain one must not cost the applied
// one its posting at the next fetch.
func TestBughuntR18AMigrationAppliedAndSaved(t *testing.T) {
	st := r18aUp(t, [][3]string{{r18aOld, "applied", "0"}, {r18aNew, "saved", "0"}})
	r18aFetch(t, st)
	r18aDump(t, st.db)
	if j, err := st.GetJob(context.Background(), 1); err != nil || len(j.Postings) == 0 {
		t.Errorf("applied job: closed %v, %d postings, %v", j.Closed, len(j.Postings), err)
	}
}
