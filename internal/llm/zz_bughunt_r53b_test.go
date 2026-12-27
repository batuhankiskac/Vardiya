// file: internal/llm/zz_bughunt_r53b_test.go
package llm

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r53bManager(t *testing.T, h http.HandlerFunc) (*Manager, *store.Store) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SaveProvider(context.Background(), model.ProviderConfig{ID: "p", Name: "P", Kind: "openai", BaseURL: srv.URL + "/v1", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(NewDeps(st), &MemoryKeys{})
	m.Sleep = func(context.Context, time.Duration) error { return nil }
	return m, st
}

// An answer blocked by the provider's content filter is billed and stays
// blocked: it is a refusal of this posting, like Message.Refusal (LM-8).
func TestR53BContentFilterIsAskedAgain(t *testing.T) {
	for _, c := range []struct {
		name, message, finish string
	}{
		{"control: refusal field", `{"role":"assistant","content":"","refusal":"I cannot help with that"}`, "stop"},
		{"finish_reason content_filter", `{"role":"assistant","content":""}`, "content_filter"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var n atomic.Int32
			m, _ := r53bManager(t, func(w http.ResponseWriter, _ *http.Request) {
				n.Add(1)
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"id":"1","object":"chat.completion","created":1,"model":"m","choices":[{"index":0,"message":%s,"finish_reason":%q}],"usage":{"prompt_tokens":3000,"completion_tokens":0,"total_tokens":3000}}`, c.message, c.finish)
			})
			_, err := m.RunOn(context.Background(), "p", Task{Name: "extract"}, Request{User: "posting"})
			if err == nil {
				t.Fatal("setup: no error")
			}
			if n.Load() != 1 || FaultOf(err) != FaultItem {
				t.Errorf("asked %d times, fault %d; want once and the fault of the item (%d): %v", n.Load(), FaultOf(err), FaultItem, err)
			}
		})
	}
}

// What the usage table of the settings counts.
func TestR53BEmbeddingsAreNotCounted(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name string
		call func(m *Manager) error
	}{
		{"control: a completion", func(m *Manager) error {
			_, err := m.RunOn(ctx, "p", Task{Name: "x"}, Request{User: "hi"})
			return err
		}},
		{"embeddings", func(m *Manager) error {
			p, err := m.Provider(ctx, "p")
			if err != nil {
				return err
			}
			_, err = p.Embed(ctx, "emb", []string{"profile", "posting"})
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, st := r53bManager(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/v1/embeddings" {
					fmt.Fprint(w, `{"object":"list","model":"emb","data":[{"object":"embedding","index":0,"embedding":[1,0]},{"object":"embedding","index":1,"embedding":[0,1]}],"usage":{"prompt_tokens":3000,"total_tokens":3000}}`)
					return
				}
				fmt.Fprint(w, `{"id":"1","object":"chat.completion","created":1,"model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3000,"completion_tokens":1,"total_tokens":3001}}`)
			})
			if err := c.call(m); err != nil {
				t.Fatal(err)
			}
			sum, err := st.UsageSummary(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(sum) != 1 || sum[0].Calls != 1 || sum[0].TokensIn != 3000 {
				t.Errorf("usage table = %+v, want one call with 3000 tokens", sum)
			}
		})
	}
}
