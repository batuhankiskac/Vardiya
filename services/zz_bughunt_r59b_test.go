// file: services/zz_bughunt_r59b_test.go
package services

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/clip"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
)

// A posting sent by the browser extension is checked like one of a mail or a board:
// its warnings must not wait for the next refresh of the sources.
func TestR59BClippedPostingIsChecked(t *testing.T) {
	ctx := context.Background()
	page := func(title, company, text string) string {
		return `<html><head><script type="application/ld+json">{"@context":"https://schema.org","@type":"JobPosting","title":"` + title +
			`","description":"<p>` + text + `</p>","hiringOrganization":{"@type":"Organization","name":"` + company +
			`"},"jobLocation":{"@type":"Place","address":{"addressLocality":"Ankara","addressCountry":"TR"}}}</script></head><body><h1>` + title + `</h1></body></html>`
	}
	for _, c := range []struct{ name, title, company, text, want string }{
		{"fraud", "Paketleme Elemanı", "Hızlı İş", "Kayıt ücreti yatırmanız gerekir. Evden çalışarak paketleme yapacaksınız.", "suspicious"},
		{"already on the employer's board", "Hemşire", "Acme", "Yoğun bakım servisimizde çalışacak hemşire arıyoruz.", "duplicate"},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := openWatchStore(t)
			board := model.Job{CanonicalKey: "acme|hemsire|ankara", Source: model.ATSLever, SourceID: "1", URL: "https://jobs.example.com/1", Title: "Hemşire",
				Company: "Acme", CompanySlug: "acme", City: "Ankara", Country: "TR", Remote: model.RemoteUnknown, EmploymentType: model.EmploymentFullTime, DescriptionText: "d"}
			if _, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{board}); err != nil {
				t.Fatal(err)
			}
			s := NewClipService(st, pipeline.New(st, llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})), &llm.MemoryKeys{})
			var id int64
			s.Emit = func(r pipeline.AddResult) { id = r.JobID }
			if _, err := s.add(ctx, clip.Page{URL: "https://kariyer.example.org/ilan/7", HTML: page(c.title, c.company, c.text)}); err != nil {
				t.Fatal(err)
			}
			codes := func() (out []string) {
				j, err := st.GetJob(ctx, id)
				if err != nil {
					t.Fatal(err)
				}
				for _, f := range j.Flags {
					out = append(out, f.Code)
				}
				return
			}
			got := codes()
			if _, err := NewQualityService(st).Rescan(ctx); err != nil {
				t.Fatal(err)
			}
			if after := codes(); len(after) != 1 || after[0] != c.want { // control: the next scan does find it
				t.Fatalf("after a scan: %v, want %s", after, c.want)
			}
			if len(got) != 1 || got[0] != c.want {
				t.Errorf("right after it was added the posting has the warnings %v, want %s", got, c.want)
			}
		})
	}
}
