package llm

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type fakeProvider struct {
	id     string
	native bool
	mu     sync.Mutex
	calls  int
	reqs   []Request
	fn     func(n int, r Request) (Response, error)
	cur    atomic.Int32
	peak   atomic.Int32
}

func (f *fakeProvider) ID() string         { return f.id }
func (f *fakeProvider) Kind() Kind         { return KindOpenAI }
func (f *fakeProvider) NativeSchema() bool { return f.native }
func (f *fakeProvider) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, ErrUnsupported
}
func (f *fakeProvider) Complete(ctx context.Context, r Request) (Response, error) {
	n := f.cur.Add(1)
	for {
		p := f.peak.Load()
		if n <= p || f.peak.CompareAndSwap(p, n) {
			break
		}
	}
	defer f.cur.Add(-1)
	f.mu.Lock()
	f.calls++
	c := f.calls
	f.reqs = append(f.reqs, r)
	f.mu.Unlock()
	time.Sleep(5 * time.Millisecond)
	return f.fn(c, r)
}

func newTestManager(t *testing.T, fp *fakeProvider, concurrency int) (*Manager, *store.Store) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	if err := st.SaveProvider(ctx, model.ProviderConfig{ID: fp.id, Name: "Fake", Kind: "openai", Preset: "openai", Model: "gpt-4o-mini", MaxConcurrency: concurrency}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(NewDeps(st), &MemoryKeys{})
	m.Sleep = func(context.Context, time.Duration) error { return nil }
	m.Factory = func(model.ProviderConfig, string) (Provider, error) { return fp, nil }
	if err := m.SetRoute(ctx, ClassBulk, Route{ProviderID: fp.id, Model: "gpt-4o-mini"}); err != nil {
		t.Fatal(err)
	}
	return m, st
}

const goodJSON = `{"name":"x","kind":"a","tags":["t"]}`

func structuredTask() Task { return Task{Class: ClassBulk, Name: "extract", PromptVersion: "v1"} }

func TestManager_CacheAndUsage(t *testing.T) {
	fp := &fakeProvider{id: "p", native: true, fn: func(int, Request) (Response, error) {
		return Response{Text: goodJSON, Usage: Usage{In: 1000, Out: 200}, Model: "gpt-4o-mini"}, nil
	}}
	m, st := newTestManager(t, fp, 2)
	ctx := context.Background()
	req := Request{User: "job text", Schema: json.RawMessage(testSchema)}

	r1, err := m.Run(ctx, structuredTask(), req)
	if err != nil || r1.Cached || string(r1.JSON) == "" {
		t.Fatalf("first: %+v %v", r1, err)
	}
	r2, err := m.Run(ctx, structuredTask(), req)
	if err != nil || !r2.Cached || string(r2.JSON) != string(r1.JSON) {
		t.Fatalf("second should be cached: %+v %v", r2, err)
	}
	if fp.calls != 1 {
		t.Errorf("provider called %d times, want 1", fp.calls)
	}
	// A new prompt version must miss the cache.
	t2 := structuredTask()
	t2.PromptVersion = "v2"
	if _, err := m.Run(ctx, t2, req); err != nil || fp.calls != 2 {
		t.Errorf("prompt version bump must re-run: calls=%d err=%v", fp.calls, err)
	}

	sum, err := st.UsageSummary(ctx)
	if err != nil || len(sum) != 1 {
		t.Fatalf("summary %+v %v", sum, err)
	}
	u := sum[0]
	if u.Calls != 2 || u.CacheHits != 1 || u.TokensIn != 2000 || u.TokensOut != 400 || !u.CostKnown || u.CostUSD <= 0 {
		t.Errorf("usage = %+v", u)
	}
}

func TestManager_RetriesTransientErrors(t *testing.T) {
	fp := &fakeProvider{id: "p", native: true, fn: func(n int, _ Request) (Response, error) {
		if n < 3 {
			return Response{}, &APIError{Status: 503, Message: "busy"}
		}
		return Response{Text: goodJSON}, nil
	}}
	m, _ := newTestManager(t, fp, 1)
	if _, err := m.Run(context.Background(), structuredTask(), Request{User: "x", Schema: json.RawMessage(testSchema)}); err != nil {
		t.Fatal(err)
	}
	if fp.calls != 3 {
		t.Errorf("calls = %d, want 3", fp.calls)
	}

	// 401 is permanent: one call only.
	fp2 := &fakeProvider{id: "p", native: true, fn: func(int, Request) (Response, error) {
		return Response{}, &APIError{Status: 401, Message: "bad key"}
	}}
	m2, st2 := newTestManager(t, fp2, 1)
	if _, err := m2.Run(context.Background(), structuredTask(), Request{User: "x"}); err == nil || fp2.calls != 1 {
		t.Errorf("401 must not retry: calls=%d err=%v", fp2.calls, err)
	}
	sum, _ := st2.UsageSummary(context.Background())
	if len(sum) != 1 || sum[0].Errors != 1 {
		t.Errorf("failed call must be logged: %+v", sum)
	}
}

func TestManager_RepairRetry(t *testing.T) {
	fp := &fakeProvider{id: "p", native: false, fn: func(n int, _ Request) (Response, error) {
		if n == 1 {
			return Response{Text: `Sure: {"name":"x","kind":"zzz","tags":[]}`}, nil // enum violation
		}
		return Response{Text: "```json\n" + goodJSON + "\n```"}, nil
	}}
	m, _ := newTestManager(t, fp, 1)
	r, err := m.Run(context.Background(), structuredTask(), Request{User: "x", Schema: json.RawMessage(testSchema)})
	if err != nil || string(r.JSON) != goodJSON {
		t.Fatalf("resp=%+v err=%v", r, err)
	}
	if fp.calls != 2 {
		t.Fatalf("calls = %d, want 2 (one repair)", fp.calls)
	}
	if !contains(fp.reqs[0].User, "JSON Schema") {
		t.Error("non-native provider must get schema instructions in the prompt")
	}
	if !contains(fp.reqs[1].User, "rejected") {
		t.Error("repair prompt must mention the rejection")
	}

	// Still invalid after the repair: permanent failure, no third call.
	fp2 := &fakeProvider{id: "p", fn: func(int, Request) (Response, error) { return Response{Text: "not json"}, nil }}
	m2, _ := newTestManager(t, fp2, 1)
	_, err = m2.Run(context.Background(), structuredTask(), Request{User: "x", Schema: json.RawMessage(testSchema)})
	if err == nil || fp2.calls != 2 {
		t.Errorf("err=%v calls=%d", err, fp2.calls)
	}
}

func TestManager_CustomValidatorTriggersRepair(t *testing.T) {
	fp := &fakeProvider{id: "p", native: true, fn: func(n int, _ Request) (Response, error) {
		if n == 1 {
			return Response{Text: `{"name":"","kind":"a","tags":[]}`}, nil
		}
		return Response{Text: goodJSON}, nil
	}}
	m, _ := newTestManager(t, fp, 1)
	task := structuredTask()
	task.Validate = func(raw json.RawMessage) error {
		var v struct{ Name string }
		_ = json.Unmarshal(raw, &v)
		if v.Name == "" {
			return errors.New("name must not be empty")
		}
		return nil
	}
	if _, err := m.Run(context.Background(), task, Request{User: "x", Schema: json.RawMessage(testSchema)}); err != nil || fp.calls != 2 {
		t.Fatalf("err=%v calls=%d", err, fp.calls)
	}
}

func TestManager_ConcurrencyLimit(t *testing.T) {
	fp := &fakeProvider{id: "p", native: true, fn: func(int, Request) (Response, error) {
		time.Sleep(20 * time.Millisecond)
		return Response{Text: "ok"}, nil
	}}
	m, _ := newTestManager(t, fp, 2)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := m.Run(context.Background(), Task{Class: ClassBulk, Name: "t", NoCache: true}, Request{User: "x" + string(rune('a'+i))})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if p := fp.peak.Load(); p > 2 || p < 1 {
		t.Errorf("peak concurrency = %d, want <= 2", p)
	}
}

func TestManager_RoutingErrorsAndKeys(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	m := NewManager(NewDeps(st), &MemoryKeys{})
	if _, err := m.Run(context.Background(), Task{Class: ClassBulk, Name: "x"}, Request{User: "x"}); err == nil {
		t.Fatal("missing routing must error")
	}
	if err := m.SetRoute(context.Background(), "bogus", Route{}); err == nil {
		t.Fatal("unknown class must error")
	}
	// Missing API key for a keyed preset is reported before any request.
	_ = st.SaveProvider(context.Background(), model.ProviderConfig{ID: "o", Name: "OpenAI", Kind: "openai", Preset: "openai", BaseURL: "https://api.openai.com/v1"})
	if _, err := m.TestConnection(context.Background(), "o", ""); err == nil {
		t.Fatal("expected missing key error")
	}
	if got, _ := (Keychain{}).Get("never-set-xyz"); got != "" {
		t.Fatal("unexpected key")
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})())
}
