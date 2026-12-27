package store

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// An older version stored and indexed the title and the employer as HTML.
func TestBughuntR32CIndexOfCleanedNames(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, n := range [][2]string{{"R&amp;D Nurse", "Globex"}, {"Satış Danışmanı", "H&amp;M"}, {"P&L Müdürü", "Acme"}, {"Garson", "Örnek"}} {
		if _, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{{CanonicalKey: n[0], Source: "lever", SourceID: n[0], URL: "https://x.example/" + n[0],
			Title: n[0], Company: n[1], CompanySlug: "co", LocationText: "İzmir", DescriptionText: "Vardiyalı iş."}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.db.Exec(`DELETE FROM schema_migrations WHERE version BETWEEN 1239 AND 1245`); err != nil {
		t.Fatal(err)
	}
	if err := st.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{"R&D": 1, "H&M": 1, "h & m satış": 1, "P&L": 1, "müdür": 1, "garson": 1, "vardiyalı": 4, "izmir": 4, "amp": 0} {
		if l, err := st.ListJobs(ctx, model.JobFilter{Query: q}, model.Page{}); err != nil || l.Total != want {
			t.Errorf("%q finds %d, want %d %v", q, l.Total, want, err)
		}
	}
}

// The provider could not be reached while the clock was wrong (its certificate
// looks expired); the retry must not wait until that date.
func TestBughuntR32CRetrySavedWithWrongClock(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		key   string
		retry time.Time
		want  bool
	}{{"later", now.Add(90 * time.Second), false}, {"due", now, true}, {"wrong", now.Add(26 * time.Hour), true}} {
		if _, err := st.Enqueue(ctx, "extract", c.key, "{}", 0); err != nil {
			t.Fatal(err)
		}
		it, ok, err := st.ClaimNext(ctx, now)
		if !ok || err != nil {
			t.Fatal(ok, err)
		}
		if _, err := st.FailItem(ctx, it, "x509", c.retry); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := st.ClaimNext(ctx, now); ok != c.want || err != nil {
			t.Errorf("%s: claimed %v, want %v %v", c.key, ok, c.want, err)
		}
		_ = st.DeleteUnfinished(ctx, "extract")
	}
}
