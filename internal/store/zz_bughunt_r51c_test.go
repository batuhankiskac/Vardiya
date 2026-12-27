// file: internal/store/zz_bughunt_r51c_test.go
package store

import (
	"bytes"
	"context"
	"encoding/csv"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A job that was never scored has no score; the CSV must not say 0.
func TestR51CSVUnscoredIsNotZero(t *testing.T) {
	ctx := context.Background()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	job := func(id string) model.Job {
		return model.Job{Source: "greenhouse", SourceID: id, CompanySlug: "acme", Company: "Acme", Title: "Nurse " + id, CanonicalKey: "acme|" + id, URL: "https://example.com/" + id}
	}
	ids, _, err := s.UpsertJobs(ctx, "2026-12-20T10:00:00Z", []model.Job{job("ranked"), job("zero"), job("unscored")})
	if err != nil {
		t.Fatal(err)
	}
	for i, score := range []float64{82, 0} {
		if err := s.SaveMatch(ctx, ids[i], MatchRecord{Status: model.MatchRanked, Score: score, At: "2026-12-20T10:00:00Z"}); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if _, err := s.JobsCSV(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(buf.String(), "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	col := map[string]int{}
	for i, h := range recs[0] {
		col[h] = i
	}
	want := map[string]string{"Nurse ranked": "82", "Nurse zero": "0", "Nurse unscored": ""}
	for _, r := range recs[1:] {
		if got := r[col["match_score"]]; got != want[r[col["title"]]] {
			t.Errorf("%s: match_score = %q, want %q", r[col["title"]], got, want[r[col["title"]]])
		}
	}
}
