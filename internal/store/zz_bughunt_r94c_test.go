package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Migration 1370: what was stored with "ß" is found, keeps its notes and state, and does
// not come in again as a new job.
func TestR94SharpSMigration(t *testing.T) {
	path, db := r17bCut(t, 1360)
	r17bExec(t, db, `INSERT INTO companies(slug,name,ats,board) VALUES ('kariyer','Kariyer.net','kariyer','feed')`,
		`INSERT INTO jobs(id,canonical_key,source,source_id,url,title,company,company_slug,city,first_seen_at,last_seen_at,user_state,closed,notes) VALUES
			(1,'groß|koch großkuche|berlin','kariyer','1','u','Koch Großküche','Groß GmbH','kariyer','Berlin','2026-12-01T00:00:00Z','2026-12-10T00:00:00Z','applied',0,'my note')`,
		`INSERT INTO jobs_fts(rowid,title,company,location_text,description_text) VALUES (1,'koch großkuche','groß gmbh','berlin','in der straße')`,
		`INSERT INTO job_sources(source,company_slug,source_id,job_id,url,first_seen_at,last_seen_at) VALUES ('kariyer','kariyer','1',1,'u','2026-12-01T00:00:00Z','2026-12-10T00:00:00Z')`,
		`INSERT INTO company_notes(company_slug,notes,updated_at) VALUES ('groß','from groß','2026-12-02T00:00:00Z'), ('gross','from gross','2026-12-01T00:00:00Z'), ('acme','other','2026-12-01T00:00:00Z')`,
		`INSERT INTO saved_searches(name,filter,created_at,last_viewed_at) VALUES ('a','{"companies":["groß","acme"],"query":"straße"}','x','x'), ('b','{"query":"x"}','x','x'), ('c','{"companies":null}','x','x')`)
	db.Close()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	for _, q := range []string{"Grossküche", "Großküche", "Strasse", "GROSS"} {
		if l, err := st.ListJobs(ctx, model.JobFilter{Query: q}, model.Page{Limit: 5}); err != nil || l.Total != 1 {
			t.Errorf("%q finds %d (%v)", q, l.Total, err)
		}
	}
	one := func(q string) (s string) {
		if err := st.db.QueryRow(q).Scan(&s); err != nil {
			t.Error(q, err)
		}
		return s
	}
	if got := one(`SELECT group_concat(company_slug || '=' || replace(notes, char(10), '/'), ';' ORDER BY company_slug) FROM company_notes`); got != "acme=other;gross=from groß//from gross" {
		t.Error(got)
	}
	if got := one(`SELECT group_concat(filter, ';' ORDER BY name) FROM saved_searches`); got != `{"companies":["gross","acme"],"query":"straße"};{"query":"x"};{"companies":null}` {
		t.Error(got)
	}
	if got := one(`SELECT canonical_key || '/' || user_state || '/' || notes FROM jobs`); got != "gross|koch grosskuche|berlin/applied/my note" {
		t.Error(got)
	}
	if n := one(`SELECT COUNT(*) FROM pragma_foreign_key_check`); n != "0" {
		t.Error("foreign keys", n)
	}
}
