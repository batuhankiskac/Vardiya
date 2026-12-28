package store

import (
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The inbox of who wants a country and no remote work, with many remote jobs. The same
// rows on site are the measure, so the speed of the machine does not matter.
func TestR95APlaceFilterSpeed(t *testing.T) {
	took := map[model.Remote]time.Duration{}
	for _, r := range []model.Remote{model.RemoteOnsite, model.RemoteRemote} {
		s := openTest(t)
		var js []model.Job
		for i := range 2000 {
			js = append(js, model.Job{CanonicalKey: fmt.Sprint("a|", i), Source: model.ATSLever, SourceID: fmt.Sprint(i), URL: "u", Title: "Koch", Company: "A", CompanySlug: "a",
				Country: "DE", Remote: r, LocationText: []string{"Berlin, Germany / Remote", "Remote / Germany", "Kassel, Germany / Remote", "Remote, Germany"}[i%4], DescriptionText: "x"})
		}
		if _, _, err := s.UpsertJobs(ctx, "2026-12-28T10:00:00Z", js); err != nil {
			t.Fatal(err)
		}
		began := time.Now()
		if _, err := s.ListJobs(ctx, model.JobFilter{Places: []string{"Germany", PlaceUnknown}, HomeCountry: "DE"}, model.Page{Limit: 50}); err != nil {
			t.Fatal(err)
		}
		took[r] = time.Since(began)
	}
	t.Log(took)
	if took[model.RemoteRemote] > 4*took[model.RemoteOnsite] {
		t.Errorf("2000 remote jobs: %v, on site %v", took[model.RemoteRemote], took[model.RemoteOnsite])
	}
}
