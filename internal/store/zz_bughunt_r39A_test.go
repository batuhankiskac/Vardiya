package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The migration empties levels that only the board's next listing can fill
// again: the boards must not answer "not modified" then.
func TestBughuntR39ALevelsReadAgain(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SyncCompanies(ctx, []model.Company{{Slug: "globex", Name: "Globex", ATS: "lever", Board: "globex"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`UPDATE companies SET etag = 'e', last_modified = 'm'; DELETE FROM schema_migrations WHERE version BETWEEN 1243 AND 1245`); err != nil {
		t.Fatal(err)
	}
	if err := st.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if etag, lm, err := st.Validators(ctx, "globex"); err != nil || etag != "" || lm != "" {
		t.Errorf("etag %q, last modified %q, %v", etag, lm, err)
	}
}

// Several places are looked up as whole words of city and location text.
func TestBughuntR39APlaceNames(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for i, c := range [][2]string{{"İstanbul", ""}, {"", "Kadıköy/Istanbul"}, {"Vancouver", "Vancouver, Canada"}, {"Van", ""}, {"", "Frankfurt am Main"}, {"", ""}} {
		id := string(rune('a' + i))
		if _, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{{CanonicalKey: id, Source: "lever", SourceID: id, URL: "https://x.example/" + id,
			Title: "Nurse", Company: "Globex", CompanySlug: "globex", City: c[0], LocationText: c[1]}}); err != nil {
			t.Fatal(err)
		}
	}
	// "-" folds to no place key, so the place filter ends up empty and matches
	// all; production behaves the same (main always wired PlaceKeys before).
	for _, c := range []struct {
		places []string
		want   int
	}{{[]string{"istanbul"}, 2}, {[]string{"Van"}, 1}, {[]string{"İstanbul", "Van", "Frankfurt am Main"}, 4}, {[]string{"am"}, 1}, {[]string{"Ankara"}, 0}, {[]string{"-"}, 6}} {
		l, err := st.ListJobs(ctx, model.JobFilter{Places: c.places}, model.Page{})
		if err != nil || l.Total != c.want {
			t.Errorf("%v: %d jobs, want %d; %v", c.places, l.Total, c.want, err)
		}
	}
}
