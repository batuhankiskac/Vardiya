package youthall

import (
	"context"
	"encoding/json"
	"math/rand"
	"regexp"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

const r14Maintenance = `<html><head><title>Youthall</title></head><body><h1>Bakım çalışması</h1><p>Sitemiz kısa bir süre için bakımdadır. Lütfen daha sonra tekrar deneyin.</p></body></html>`

// The sitemaps answer, the job page is a maintenance page with status 200.
func TestBughuntR14BMaintenancePageAsJob(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	site := newFakeSite(t)
	const a, b = "/tr/Shell/it-infrastructure-internship_1330/", "/tr/carrefoursa/uzun-donem-insan-kaynaklari-stajyeri_4/"
	c := &Crawler{Store: st, Fetcher: webfetch.New(site.srv.Client()), Base: site.srv.URL}
	ctx := context.Background()
	titles := func() []string {
		if _, err := c.Run(ctx); err != nil {
			t.Fatal(err)
		}
		l, err := st.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, j := range l.Items {
			out = append(out, j.Company+" / "+j.Title)
		}
		return out
	}
	site.jobs[a] = "2026-12-11T22:24:28+03:00"
	site.pages[a] = fixture(t, "job_shell.html")
	if got := titles(); len(got) != 1 {
		t.Fatal(got)
	}
	site.jobs[a], site.jobs[b] = "2026-12-12T22:24:28+03:00", "2026-12-12T22:24:28+03:00"
	site.pages[a], site.pages[b] = r14Maintenance, r14Maintenance
	if got := titles(); len(got) != 1 {
		t.Errorf("during maintenance: open = %q, want only the Shell job", got)
	}
	site.pages[a], site.pages[b] = fixture(t, "job_shell.html"), fixture(t, "job_carrefoursa.html")
	if got := titles(); len(got) != 2 || got[0] == "Youthall / Bakım çalışması" || got[1] == "Youthall / Bakım çalışması" {
		t.Errorf("after recovery: open = %q, want the Shell and CarrefourSA jobs", got)
	}
}

var r14LD = regexp.MustCompile(`(?s)(<script[^>]*application/ld\+json[^>]*>)(.*?)(</script>)`)

func TestBughuntR14BMutatedFixtures(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	vals := []any{nil, "", "x", 0.0, 12.5, true, []any{}, map[string]any{}, []any{"a", 1.0}, []any{map[string]any{"@type": "Place"}}}
	for _, f := range []string{"job_shell.html", "job_carrefoursa.html", "program_henkel.html"} {
		page := fixture(t, f)
		for i := 0; i < 600; i++ {
			mut := r14LD.ReplaceAllStringFunc(page, func(s string) string {
				m := r14LD.FindStringSubmatch(s)
				var v any
				if json.Unmarshal([]byte(m[2]), &v) != nil {
					return s
				}
				var maps []map[string]any
				var walk func(any)
				walk = func(x any) {
					switch y := x.(type) {
					case map[string]any:
						maps = append(maps, y)
						for _, e := range y {
							walk(e)
						}
					case []any:
						for _, e := range y {
							walk(e)
						}
					}
				}
				walk(v)
				for n := 1 + r.Intn(3); n > 0 && len(maps) > 0; n-- {
					o := maps[r.Intn(len(maps))]
					for k := range o {
						if r.Intn(2) == 0 {
							delete(o, k)
						} else {
							o[k] = vals[r.Intn(len(vals))]
						}
						break
					}
				}
				b, _ := json.Marshal(v)
				return m[1] + string(b) + m[3]
			})
			raw, _, ok := BuildRawJob(mut, "https://www.youthall.com/tr/x/y_1/")
			if ok && (raw.Title == "" || raw.SourceID == "" || raw.URL == "") {
				t.Fatalf("%s #%d: %+v", f, i, raw)
			}
		}
	}
}
