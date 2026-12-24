package store

import (
	"context"
	"fmt"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The name of the home country is not looked for inside other words either:
// "India" is in "Indiana".
func TestBughuntR37CRemotePlaceWholeWords(t *testing.T) {
	ctx := context.Background()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var jobs []model.Job
	for i, p := range []struct{ loc, country string }{
		{"Remote - Indiana, United States", "US"},
		{"Remote (India, Singapore)", "SG"},
		{"REMOTE/INDIA, Singapore", "SG"},
	} {
		jobs = append(jobs, model.Job{Source: model.ATSManual, SourceID: fmt.Sprint(i), Title: p.loc, Company: "X", CompanySlug: "x",
			CanonicalKey: fmt.Sprintf("x|%d|", i), LocationText: p.loc, Country: p.country, Remote: model.RemoteRemote})
	}
	ids, _, err := s.UpsertJobs(ctx, "2026-12-01T00:00:00Z", jobs)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.JobIDs(ctx, model.JobFilter{Places: []string{PlaceRemote}, HomeCountry: "IN"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	in := map[int64]bool{}
	for _, id := range got {
		in[id] = true
	}
	if in[ids[0]] || !in[ids[1]] || !in[ids[2]] {
		t.Errorf("remote for India = %v of %v, want the last two", got, ids)
	}
}
