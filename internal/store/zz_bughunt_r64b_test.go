package store

import (
	"bytes"
	"context"
	"encoding/csv"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 64, reviewer B: the address in the CSV is the one the app opens.
func TestR64BCSVAddress(t *testing.T) {
	ctx := context.Background()
	const now = "2026-12-16T10:00:00Z"
	for _, c := range []struct {
		name string
		prep string // SQL after the merge
		want string
	}{
		{"own posting gone, the merged copy is online", `UPDATE job_sources SET active = 0 WHERE source_id = 'a'`, "https://b.example/2"},
		{"control: own posting online", ``, "https://a.example/1"},
		{"control: the job is closed", `UPDATE job_sources SET active = 0; UPDATE jobs SET closed = 1`, "https://a.example/1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			mk := func(key, id, url string) model.Job {
				return model.Job{CanonicalKey: key, Source: model.ATSLever, SourceID: id, URL: url, ApplyURL: url, Title: "Nurse", Company: "Acme", CompanySlug: "acme",
					Postings: []model.Posting{{Source: model.ATSLever, SourceID: id, URL: url, ApplyURL: url, Active: true}}}
			}
			ids, _, err := st.UpsertJobs(ctx, now, []model.Job{mk("acme|nurse|a", "a", "https://a.example/1"), mk("acme|nurse|b", "b", "https://b.example/2")})
			if err != nil {
				t.Fatal(err)
			}
			if err := st.MergeJobs(ctx, ids[1], ids[0], now); err != nil {
				t.Fatal(err)
			}
			if _, err := st.db.Exec(c.prep); c.prep != "" && err != nil {
				t.Fatal(err)
			}
			j, err := st.GetJob(ctx, ids[0])
			if err != nil || j.URL != c.want {
				t.Fatalf("setup: the app opens %q, want %q (%v)", j.URL, c.want, err)
			}
			var b bytes.Buffer
			if _, err := st.JobsCSV(ctx, &b); err != nil {
				t.Fatal(err)
			}
			rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(b.String(), "\ufeff"))).ReadAll()
			if err != nil || len(rows) != 2 {
				t.Fatalf("%d rows, %v", len(rows), err)
			}
			if rows[1][5] != c.want || rows[1][6] != c.want {
				t.Errorf("CSV url = %q, apply_url = %q; the app opens %q", rows[1][5], rows[1][6], c.want)
			}
		})
	}
}
