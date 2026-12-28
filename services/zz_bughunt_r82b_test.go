package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/clip"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
)

// Control (passes): real HTTP, the same page sent twice at once is one job, two pages are two,
// and a wrong token, a website and a page above the limit store nothing.
func TestR82BClipTwoAtOnce(t *testing.T) {
	st := openWatchStore(t)
	s := NewClipService(st, pipeline.New(st, llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})), &llm.MemoryKeys{})
	tok := clip.NewToken()
	srv, host, err := clip.Start(0, tok, s.add)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	page := func(n, title string) string {
		b, _ := json.Marshal(map[string]string{"url": "https://jobs.example.com/" + n, "html": `<html><head><title>` + title + `</title><script type="application/ld+json">{"@context":"https://schema.org","@type":"JobPosting","title":"` + title + `","description":"` + strings.Repeat("Care for patients on the ward. ", 20) + `","hiringOrganization":{"@type":"Organization","name":"Ornek Hospital"},"datePosted":"2026-12-20"}</script></head><body><h1>` + title + `</h1></body></html>`})
		return string(b)
	}
	send := func(body, token, origin string) (int, string) {
		req, _ := http.NewRequest("POST", "http://"+host+"/clip", strings.NewReader(body))
		req.Header.Set("Origin", origin)
		req.Header.Set(clip.TokenHeader, token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, err.Error()
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	const ext = "chrome-extension://abcdefghijklmnop"
	var wg sync.WaitGroup
	for _, b := range []string{page("1", "Ward Nurse"), page("1", "Ward Nurse"), page("2", "Pastry Chef")} {
		wg.Go(func() {
			if code, body := send(b, tok, ext); code != 200 {
				t.Errorf("%d %s", code, body)
			}
		})
	}
	wg.Wait()
	send(page("3", "Driver"), strings.Repeat("0", 32), ext)
	send(page("4", "Driver"), tok, "https://evil.example")
	var n int
	if err := st.DB().QueryRowContext(context.Background(), `SELECT count(*) FROM jobs`).Scan(&n); err != nil || n != 2 {
		t.Errorf("%d jobs, want 2 (%v)", n, err)
	}
}
