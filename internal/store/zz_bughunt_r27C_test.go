package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Public calls stored before the call id was part of the key: the applied job
// stays with the call it shows, the other call becomes a job of its own.
func TestBughuntR27CPublicCallKeyMigration(t *testing.T) {
	ctx := t.Context()
	st := r9bStore(t)
	const src, key = model.ATSKariyerKapisi, "ornek universitesi|personel alimi|"
	old := r11dJob(src, "kariyerkapisi", "a", key, "Personel Alımı")
	old.Postings = []model.Posting{{Source: src, SourceID: "a", URL: old.URL}, {Source: src, SourceID: "b", URL: "https://kariyerkapisi/b"}}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{old})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, ids[0], model.StateApplied); err != nil {
		t.Fatal(err)
	}
	b, err := migrationFS.ReadFile("migrations/1237_public_call_keys.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.ExecContext(ctx, string(b)); err != nil {
		t.Fatal(err)
	}
	now, _, err := st.UpsertJobs(ctx, "2026-12-11T00:00:00Z", []model.Job{r11dJob(src, "kariyerkapisi", "b", key+"|b", "Personel Alımı"),
		r11dJob(src, "kariyerkapisi", "a", key+"|a", "Personel Alımı")})
	if err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(ctx, ids[0]); now[1] != ids[0] || now[0] == ids[0] || j.SourceID != "a" || j.UserState != model.StateApplied || len(j.Postings) != 1 {
		t.Errorf("applied job: ids %v, posting %s, state %s, %d postings", now, j.SourceID, j.UserState, len(j.Postings))
	}
}
