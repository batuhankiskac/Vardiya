package services

import (
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// R78B-2: a job read through both sources of one board keeps its star when the employer
// renames it, stays open while it is online, and closes when it is gone although the
// user's own source was removed.
func TestR78JobOfTwoSourcesOfOneBoard(t *testing.T) {
	for _, removed := range []bool{false, true} {
		ctx := t.Context()
		st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		if err := st.SyncCompanies(ctx, []model.Company{{Slug: "binance", Name: "Binance", ATS: model.ATSGreenhouse, Board: "binance", Countries: []string{"TR"}}}); err != nil {
			t.Fatal(err)
		}
		post := func(id, title string) sources.RawJob {
			return sources.RawJob{SourceID: id, Title: title, LocationText: "Istanbul, Turkey", URL: "https://boards.example/" + id, DescriptionHTML: "<p>Work.</p>"}
		}
		b := &r78Board{jobs: []sources.RawJob{post("1", "Accountant"), post("2", "Lawyer")}}
		col := collect.New(st, sources.Registry{model.ATSGreenhouse: b}, collect.Options{})
		s := NewSourceService(st, col, nil)
		fetch := func() {
			t.Helper()
			if _, err := col.FetchAll(ctx); err != nil {
				t.Fatal(err)
			}
		}
		one := func(state model.UserState, closed bool) {
			t.Helper()
			rows, err := st.DB().Query(`SELECT title, user_state, closed FROM jobs WHERE title <> 'Lawyer'`)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			n := 0
			for rows.Next() {
				var title, got string
				var c bool
				if err := rows.Scan(&title, &got, &c); err != nil {
					t.Fatal(err)
				}
				if n++; got != string(state) || c != closed {
					t.Errorf("removed %v: %s is %s, closed %v; want %s, %v", removed, title, got, c, state, closed)
				}
			}
			if n != 1 {
				t.Errorf("removed %v: %d jobs, want 1", removed, n)
			}
		}
		slug, err := s.AddCompany(ctx, "Binance", model.ATSGreenhouse, "binance", "")
		if err != nil {
			t.Fatal(err)
		}
		fetch()
		one(model.StateNew, false)
		var id int64
		if err := st.DB().QueryRow(`SELECT id FROM jobs WHERE title = 'Accountant'`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err := st.SetUserState(ctx, id, model.StateSaved); err != nil {
			t.Fatal(err)
		}
		b.jobs[0].Title = "Senior Accountant"
		fetch()
		one(model.StateSaved, false)
		if removed {
			if err := s.RemoveCompany(ctx, slug); err != nil {
				t.Fatal(err)
			}
			fetch()
			one(model.StateSaved, false)
		}
		b.jobs = b.jobs[1:]
		fetch()
		one(model.StateSaved, true)
	}
}
