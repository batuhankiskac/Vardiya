package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/clip"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type r67bProv struct {
	bad   atomic.Bool // the key has expired
	calls atomic.Int64
}

func (*r67bProv) ID() string         { return "fake" }
func (*r67bProv) Kind() llm.Kind     { return llm.KindOpenAI }
func (*r67bProv) NativeSchema() bool { return true }
func (*r67bProv) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}
func (p *r67bProv) Complete(context.Context, llm.Request) (llm.Response, error) {
	p.calls.Add(1)
	if p.bad.Load() {
		return llm.Response{}, &llm.APIError{Status: 401, Message: "invalid api key"}
	}
	return llm.Response{Text: `{"employment_type":"internship","seniority":"intern","remote":"unknown","city":null,"country":null,"deadline":null,"language":"en","role_category":"software","skills_required":[],"skills_nice":[],"requirements":{"class_years":null,"gpa_min":null,"graduation_window":null,"languages":[],"other":[]},"salary_text":null,"summary_tr":"ok","evidence":[]}`,
		Usage: llm.Usage{In: 1, Out: 1}}, nil
}

func r67bPipe(t *testing.T) (*store.Store, *pipeline.Pipeline, *r67bProv) {
	t.Helper()
	st, prov := openWatchStore(t), &r67bProv{}
	if err := st.SaveProvider(ctx67, model.ProviderConfig{ID: "fake", Name: "Fake", Kind: "openai", Preset: "openai", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	mgr := llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})
	mgr.Sleep = func(context.Context, time.Duration) error { return nil }
	mgr.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return prov, nil }
	if err := mgr.SetRoute(ctx67, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	p := pipeline.New(st, mgr)
	p.RetryDelay = time.Millisecond
	return st, p, prov
}

var ctx67 = context.Background()

func r67bJobs(prefix string, n int) []model.Job {
	var out []model.Job
	for i := range n {
		id := fmt.Sprintf("%s-%d", prefix, i)
		out = append(out, model.Job{CanonicalKey: "acme|" + id, Source: model.ATSLever, SourceID: id, URL: "https://x/" + id, Title: "Go Intern " + id,
			Company: "Acme", CompanySlug: "acme", Remote: model.RemoteUnknown, EmploymentType: model.EmploymentUnknown, RoleCategory: "other",
			DescriptionText: "We look for an intern who knows Go and PostgreSQL. Posting number " + id + ".",
			Postings:        []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x/" + id}}})
	}
	return out
}

func r67bIdle(t *testing.T, st *store.Store) {
	t.Helper()
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if pend, run, _, _, err := st.QueueCounts(ctx67, store.KindExtract); err == nil && pend+run == 0 {
			return
		}
	}
	t.Fatal("the queue did not empty")
}

// R67B: "Extract new jobs automatically" with an expired key for one night.
// Once the key works, the next refresh must take the jobs of that night too.
func TestBughuntR67BAutoExtractAfterExpiredKey(t *testing.T) {
	for _, c := range []struct {
		name string
		bad  bool
	}{{"key expired in the first night", true}, {"control: key fine", false}} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(ctx67)
			defer cancel()
			st, p, prov := r67bPipe(t)
			s := NewPipelineService(p, nil)
			p.Now = func() time.Time { return time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC) } // switched on that day
			before, _, err := st.UpsertJobs(ctx, "2026-12-01T06:00:00Z", r67bJobs("old", 1))  // before the switch
			if err != nil {
				t.Fatal(err)
			}
			if err := s.SetAutoExtract(ctx, true); err != nil {
				t.Fatal(err)
			}
			if err := p.Start(ctx); err != nil {
				t.Fatal(err)
			}
			prov.bad.Store(c.bad)
			first, _, err := st.UpsertJobs(ctx, "2026-12-20T06:00:00Z", r67bJobs("first", 3))
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetUserState(ctx, first[2], model.StateHidden); err != nil {
				t.Fatal(err)
			}
			s.ExtractNewSince(ctx, "2026-12-20T06:00:00Z")
			r67bIdle(t, st)
			prov.bad.Store(false) // the user enters a new key
			second, _, err := st.UpsertJobs(ctx, "2026-12-21T06:00:00Z", r67bJobs("second", 2))
			if err != nil {
				t.Fatal(err)
			}
			s.ExtractNewSince(ctx, "2026-12-21T06:00:00Z")
			r67bIdle(t, st)
			status := func(id int64) string {
				j, err := st.GetJob(ctx, id)
				if err != nil {
					t.Fatal(err)
				}
				return j.ExtractionStatus
			}
			for _, id := range second {
				if got := status(id); got != model.ExtractionDone {
					t.Errorf("control: job of the second refresh = %q", got)
				}
			}
			for _, id := range first[:2] {
				if got := status(id); got != model.ExtractionDone {
					t.Errorf("job of the first refresh = %q, want done", got)
				}
			}
			if a, b := status(first[2]), status(before[0]); a != "" || b != "" {
				t.Errorf("control: hidden %q, from before the switch %q must stay unread", a, b)
			}
		})
	}
}

// R67B: a refresh with more new jobs than one batch.
func TestBughuntR67BAutoExtractManyNew(t *testing.T) {
	for _, n := range []int{150, 260} {
		ctx, cancel := context.WithCancel(ctx67)
		st, p, _ := r67bPipe(t)
		s := NewPipelineService(p, nil)
		p.Now = func() time.Time { return time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC) } // switched on that day
		_ = s.SetAutoExtract(ctx, true)
		if err := p.Start(ctx); err != nil {
			t.Fatal(err)
		}
		if _, _, err := st.UpsertJobs(ctx, "2026-12-20T06:00:00Z", r67bJobs("a", n)); err != nil {
			t.Fatal(err)
		}
		s.ExtractNewSince(ctx, "2026-12-20T06:00:00Z")
		r67bIdle(t, st)
		s.ExtractNewSince(ctx, "2026-12-21T06:00:00Z") // the next refresh, with nothing new
		r67bIdle(t, st)
		var done int
		if err := st.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE extraction_status = 'done'`).Scan(&done); err != nil {
			t.Fatal(err)
		}
		if done != n {
			t.Errorf("%d new jobs: only %d read after two refreshes", n, done)
		}
		cancel()
	}
}

func r67bSend(t *testing.T, port int, tok, url, html string) (int, clip.Added, string) {
	t.Helper()
	body, _ := json.Marshal(clip.Page{URL: url, HTML: html})
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/clip", port), strings.NewReader(string(body)))
	req.Header.Set("Origin", "chrome-extension://abc")
	req.Header.Set(clip.TokenHeader, tok)
	res, err := http.DefaultTransport.(*http.Transport).Clone().RoundTrip(req)
	if err != nil {
		return 0, clip.Added{}, err.Error()
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var a clip.Added
	_ = json.Unmarshal(raw, &a)
	return res.StatusCode, a, string(raw)
}

const r67bPage = `<html><head><title>Go Intern</title><script type="application/ld+json">{"@context":"https://schema.org","@type":"JobPosting","title":"Go Intern","description":"We look for an intern who knows Go and PostgreSQL and likes to learn. The team works in Istanbul and builds services for logistics.","hiringOrganization":{"@type":"Organization","name":"Acme"},"jobLocation":{"@type":"Place","address":{"@type":"PostalAddress","addressLocality":"Istanbul","addressCountry":"TR"}}}</script></head><body><h1>Go Intern</h1></body></html>`

// R67B: the browser extension over restarts, a new token and a page saved twice.
func TestBughuntR67BClipOverWeeks(t *testing.T) {
	st, p, _ := r67bPipe(t)
	keys := &llm.MemoryKeys{}
	free, addr, err := clip.Start(0, "x", nil)
	if err != nil {
		t.Fatal(err)
	}
	free.Stop()
	var port int
	fmt.Sscanf(addr, "127.0.0.1:%d", &port)
	mk := func() *ClipService { s := NewClipService(st, p, keys); s.port = port; return s }
	a := mk()
	if got, err := a.SetEnabled(ctx67, true); err != nil || !got.Running {
		t.Fatalf("%+v %v", got, err)
	}
	tok, _ := a.Token()
	const url = "https://acme.example/jobs/1"
	code, add, raw := r67bSend(t, port, tok, url, r67bPage)
	if code != 200 || !add.Created {
		t.Fatalf("first: %d %s", code, raw)
	}
	if code, add, raw = r67bSend(t, port, tok, url, r67bPage); code != 200 || add.Created {
		t.Errorf("twice: %d %s", code, raw)
	}
	_ = a.ServiceShutdown()
	b := mk()
	if err := b.ServiceStartup(ctx67, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	if code, _, raw = r67bSend(t, port, tok, url, r67bPage); code != 200 {
		t.Errorf("after a restart: %d %s", code, raw)
	}
	if _, err := b.NewToken(ctx67); err != nil {
		t.Fatal(err)
	}
	if code, _, raw = r67bSend(t, port, tok, url, r67bPage); code != 401 {
		t.Errorf("old token: %d %s", code, raw)
	}
	tok, _ = b.Token()
	var id int64
	if err := st.DB().QueryRow(`SELECT id FROM jobs`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	// closed job, saved again: open again
	if _, err := st.DB().Exec(`UPDATE jobs SET closed = 1`); err != nil {
		t.Fatal(err)
	}
	_, _, raw = r67bSend(t, port, tok, url, r67bPage)
	if j, _ := st.GetJob(ctx67, id); j.Closed {
		t.Errorf("a closed job saved again stays closed; the answer was %s", raw)
	}
	if err := st.SetUserState(ctx67, id, model.StateHidden); err != nil {
		t.Fatal(err)
	}
	_, _, raw = r67bSend(t, port, tok, url, r67bPage)
	j, _ := st.GetJob(ctx67, id)
	t.Logf("hidden job saved again: state %q, answer %s", j.UserState, raw)

	// The port is held for a moment while the app starts (the closing old instance).
	_ = b.ServiceShutdown()
	held, _, err := clip.Start(port, "x", nil)
	if err != nil {
		t.Fatal(err)
	}
	c := mk()
	defer c.ServiceShutdown()
	_ = c.ServiceStartup(ctx67, application.ServiceOptions{})
	held.Stop()
	got, _ := c.Status(ctx67)
	t.Logf("port free again: %+v", got)
}
