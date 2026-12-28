// file: services/zz_bughunt_r61a_test.go
package services

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/clip"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
)

// The scan after an added posting (R59B-6) also closes old ones: a posting the user
// sees online and sends to the app is "closed" at once because it is 70 days old.
func TestR61AAddedPostingIsNotClosedAtOnce(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name string
		age  int
	}{{"control: 20 days old", 20}, {"70 days old", 70}} {
		t.Run(c.name, func(t *testing.T) {
			st := openWatchStore(t)
			s := NewClipService(st, pipeline.New(st, llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})), &llm.MemoryKeys{})
			var id int64
			s.Emit = func(r pipeline.AddResult) { id = r.JobID }
			html := `<html><head><script type="application/ld+json">{"@context":"https://schema.org","@type":"JobPosting","title":"Hemşire","datePosted":"` +
				time.Now().AddDate(0, 0, -c.age).Format("2006-01-02") + `","description":"<p>Yoğun bakım servisimizde çalışacak hemşire arıyoruz.</p>","hiringOrganization":{"@type":"Organization","name":"Acme"}}</script></head><body><h1>Hemşire</h1></body></html>`
			if _, err := s.add(ctx, clip.Page{URL: "https://kariyer.example.org/ilan/7", HTML: html}); err != nil {
				t.Fatal(err)
			}
			j, err := st.GetJob(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if j.PostedAt == "" || j.UserState != model.StateNew {
				t.Fatalf("setup: %q %s", j.PostedAt, j.UserState)
			}
			if j.Closed {
				t.Errorf("the posting the user has just added is closed (flags %+v)", j.Flags)
			}
		})
	}
}
