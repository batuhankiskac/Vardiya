package autopilot

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The big number of the Today screen counts every match, not only the listed ones.
func TestBughuntR28FMatchTotal(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var jobs []model.Job
	for i := range 20 {
		id := fmt.Sprint(i)
		jobs = append(jobs, model.Job{CanonicalKey: "k" + id, Source: model.ATSLever, SourceID: id, URL: "https://x/" + id, Title: "Nurse " + id, Company: "Acme", CompanySlug: "acme",
			Postings: []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x/" + id}}})
	}
	if _, err := st.ApplyFetch(ctx, "acme", model.FormatTime(now.Add(-time.Hour)), jobs); err != nil {
		t.Fatal(err)
	}
	// One is under the threshold and one is already triaged.
	if _, err := st.DB().Exec(`UPDATE jobs SET match_status = 'ranked', match_score = CASE source_id WHEN '0' THEN 10 ELSE 80 END, user_state = CASE source_id WHEN '1' THEN 'saved' ELSE 'new' END`); err != nil {
		t.Fatal(err)
	}
	today, err := BuildToday(ctx, st, nil, Status{Threshold: 60}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(today.Matches) != matchLimit || today.MatchTotal != 18 {
		t.Errorf("listed %d, total %d; want %d and 18", len(today.Matches), today.MatchTotal, matchLimit)
	}
}
