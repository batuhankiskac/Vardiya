// file: internal/autopilot/zz_bughunt_r50b_test.go
package autopilot

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// A saved job whose posting closed while the app was off is named on "Bugün"
// after the first fetch, however long the app was off.
func TestR50ClosedWhileTheAppWasOff(t *testing.T) {
	ctx := context.Background()
	for _, days := range []int{1, 2, 4, 14} {
		t.Run(fmt.Sprint(days, " days"), func(t *testing.T) {
			st, err := store.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			job := func(id string) model.Job {
				return model.Job{CanonicalKey: "acme|" + id + "|x", Source: model.ATSLever, SourceID: id, URL: "https://x.example/" + id, Title: id, Company: "Acme", CompanySlug: "acme"}
			}
			back := time.Now().UTC().Truncate(time.Second)
			if _, err := st.ApplyFetch(ctx, "acme", model.FormatTime(back.AddDate(0, 0, -days)), []model.Job{job("cook"), job("nurse")}); err != nil {
				t.Fatal(err)
			}
			if err := st.SetUserState(ctx, 1, model.StateSaved); err != nil {
				t.Fatal(err)
			}
			r, err := st.ApplyFetch(ctx, "acme", model.FormatTime(back), []model.Job{job("nurse")})
			if err != nil || r.Closed != 1 {
				t.Fatalf("closed %d, %v", r.Closed, err)
			}
			s, err := SinceYesterday(ctx, st, back.Add(time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			if len(s.ClosedSaved) != 1 {
				t.Errorf("closed by the fetch a minute ago: %d jobs named, want 1", len(s.ClosedSaved))
			}
		})
	}
}
