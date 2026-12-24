package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Rows from before entities were decoded: the update must not take the score of
// an untouched job, the employer's notes, its watchlist entry or a saved view.
func TestBughuntR31CPlainNamesMigration(t *testing.T) {
	ctx := t.Context()
	st := r9bStore(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	row := func(key, title, company string) model.Job {
		j := r11dJob(model.ATSRemoteOK, "remoteok", "1", key, title)
		j.Company = company
		return j
	}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{row("johnson amp johnson|r amp d nurse|", "R&amp;D Nurse", "Johnson &amp; Johnson")})
	must(err)
	must(st.ApplyExtraction(ctx, ids[0], Patch{Summary: "read"}, "2026-12-10T01:00:00Z"))
	must(st.SaveMatch(ctx, ids[0], MatchRecord{Status: model.MatchRanked, Score: 88, Profile: "p", Hash: "h", At: "2026-12-10T02:00:00Z"}))
	must(st.AddWatchedCompany(ctx, "remoteok", "Johnson &amp; Johnson"))
	must(st.AddWatchedCompany(ctx, "pandlt", "P&LT; Works"))
	must(st.SetCompanyNotes(ctx, "johnsonampjohnson", "old note"))
	must(st.SetCompanyNotes(ctx, "johnsonjohnson", "note"))
	must(st.SetCompanyNotes(ctx, "other", "stays"))
	view, err := st.CreateSavedSearch(ctx, "view", model.JobFilter{Companies: []string{"johnsonampjohnson", "acme"}})
	must(err)
	_, err = st.db.ExecContext(ctx, `INSERT INTO saved_searches(name, filter, created_at, last_viewed_at) VALUES ('broken', '{', '', '')`)
	must(err)

	b, err := migrationFS.ReadFile("migrations/1239_plain_names.sql")
	must(err)
	for range 2 { // a second run changes nothing
		_, err = st.db.ExecContext(ctx, string(b))
		must(err)
	}
	now, _, err := st.UpsertJobs(ctx, "2026-12-11T00:00:00Z", []model.Job{row("johnson johnson|r d nurse|", "R&D Nurse", "Johnson & Johnson")})
	must(err)
	j, err := st.GetJob(ctx, ids[0])
	must(err)
	if now[0] != ids[0] || j.MatchScore != 88 || j.Summary != "read" || j.Title != "R&D Nurse" || j.Company != "Johnson & Johnson" {
		t.Errorf("job %d (was %d): score %v, summary %q, %q at %q", now[0], ids[0], j.MatchScore, j.Summary, j.Title, j.Company)
	}
	if on, _ := st.IsWatchedCompany(ctx, j.EmployerSlug); !on {
		t.Error("the employer is no longer watched")
	}
	if n, _ := st.CompanyNotes(ctx, j.EmployerSlug); n != "note\n\nold note" && n != "old note\n\nnote" {
		t.Errorf("notes of the employer: %q", n)
	}
	if n, _ := st.CompanyNotes(ctx, "other"); n != "stays" {
		t.Errorf("notes of another employer: %q", n)
	}
	v, err := st.SavedSearch(ctx, view.ID)
	must(err)
	if l, err := st.ListJobs(ctx, v.Filter, model.Page{Limit: 5}); err != nil || l.Total != 1 || len(v.Filter.Companies) != 2 {
		t.Errorf("saved view %+v: %d jobs, %v", v.Filter.Companies, l.Total, err)
	}
}
