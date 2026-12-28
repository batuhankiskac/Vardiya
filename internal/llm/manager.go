package llm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Route is the provider+model chosen for a task class.
type Route struct {
	ProviderID string `json:"providerId"`
	Model      string `json:"model"`
}

// Task describes one kind of LLM work for caching, logging and validation.
type Task struct {
	Class         string // ClassBulk | ClassQuality (routing)
	Name          string // "extract", "test", ...
	PromptVersion string // bump when the prompt or schema changes: invalidates the cache
	// Validate runs on the parsed JSON of structured tasks (semantic checks
	// beyond the schema). A failure triggers the single repair retry.
	Validate func(json.RawMessage) error
	NoCache  bool
	// Keep reports an answer worth caching. One that is well formed but says
	// nothing is used once; asking again asks the model.
	Keep func(json.RawMessage) bool
	// Fresh skips a cached answer but still stores the new one: the user asked
	// for a new result ("regenerate"), not for the same reply again.
	Fresh bool
	// Attempts overrides Manager.MaxAttempts for this task (0 = default).
	Attempts int
}

type entry struct {
	cfg model.ProviderConfig
	p   Provider
	sem chan struct{}
}

// Manager routes tasks to providers and wraps every call with the shared
// policies: cache, per-provider concurrency, retries with backoff, timeouts,
// structured-output validation + repair, and usage logging. Persistence goes
// through the small ports of deps.go; the Manager never sees the store schema.
type Manager struct {
	providers ProviderStore
	config    ConfigStore
	cache     Cache
	usage     UsageLog
	keys      KeyStore

	// Factory builds a provider from its config and API key. Tests replace it.
	Factory func(cfg model.ProviderConfig, apiKey string) (Provider, error)
	// Sleep waits between retries (tests replace it with a no-op).
	Sleep func(ctx context.Context, d time.Duration) error
	// MaxAttempts bounds retries of one call (default 3).
	MaxAttempts int

	mu      sync.Mutex
	entries map[string]*entry
	gen     int                      // counts changes of a provider or route
	running map[string]chan struct{} // cache keys being asked for; closed when done
}

// NewManager builds a manager over the given persistence ports and key store.
// The production wiring is NewDeps(st) with st = *store.Store at the
// composition root; tests can pass fakes per port.
func NewManager(deps Deps, keys KeyStore) *Manager {
	return &Manager{providers: deps.Providers, config: deps.Config, cache: deps.Cache, usage: deps.Usage, keys: keys, MaxAttempts: 3, entries: map[string]*entry{}, running: map[string]chan struct{}{}, Sleep: sleepCtx}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Provider returns the live provider instance of a configured provider
// (used for embeddings, which bypass the task machinery).
func (m *Manager) Provider(ctx context.Context, id string) (Provider, error) {
	e, err := m.get(ctx, id)
	if err != nil {
		return nil, err
	}
	return e.p, nil
}

// Keys exposes the key store (services set/delete keys through it).
func (m *Manager) Keys() KeyStore { return m.keys }

// Invalidate forgets a cached provider instance (after config/key changes).
func (m *Manager) Invalidate(id string) {
	m.mu.Lock()
	delete(m.entries, id)
	m.gen++
	m.mu.Unlock()
}

// Revision changes with every change of a provider or route: a refusal of a call begun
// before says nothing about the provider of now.
func (m *Manager) Revision() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.gen
}

// reservedKey: the key store also holds the mailbox password, and a provider of
// an imported backup may carry its name. Windows ignores the case.
func reservedKey(id string) bool {
	return strings.HasPrefix(strings.ToLower(id), model.KeyEmailIMAPPrefix)
}

func (m *Manager) get(ctx context.Context, id string) (*entry, error) {
	m.mu.Lock()
	if e, ok := m.entries[id]; ok {
		m.mu.Unlock()
		return e, nil
	}
	gen := m.gen
	m.mu.Unlock()
	cfg, err := m.providers.Provider(ctx, id)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, err // the database could not be read, or the app is closing
	}
	if err != nil {
		return nil, Permanent(i18n.NewError("llm.err.providerNotFound", id))
	}
	if reservedKey(id) {
		return nil, Permanent(i18n.NewError("llm.err.providerNotFound", id))
	}
	key, kerr := m.keys.Get(id)
	if kerr != nil && !errors.Is(kerr, ErrNoKey) {
		return nil, fmt.Errorf(i18n.L("llm.err.keyUnreadable"), kerr)
	}
	p, err := m.build(cfg, key)
	if err != nil {
		return nil, err
	}
	n := cfg.MaxConcurrency
	if n <= 0 {
		n = DefaultConcurrency(Kind(cfg.Kind), cfg.Preset)
	}
	e := &entry{cfg: cfg, p: p, sem: make(chan struct{}, n)}
	if a, ok := p.(*OpenAICompat); ok { // billed like the calls that go through RunOn
		a.OnEmbed = func(ctx context.Context, mdl string, u Usage, err error, d time.Duration) {
			m.logCall(ctx, e, Task{Name: "embed"}, Request{Model: mdl}, Response{Usage: u}, err, d)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.entries[id]; ok {
		return existing, nil // lost a race: keep one semaphore per provider
	}
	if m.gen == gen { // else the config or key read above may be outdated
		m.entries[id] = e
	}
	return e, nil
}

func (m *Manager) build(cfg model.ProviderConfig, key string) (Provider, error) {
	if m.Factory != nil {
		return m.Factory(cfg, key)
	}
	preset, _ := PresetByID(cfg.Preset)
	switch Kind(cfg.Kind) {
	case KindOpenAI:
		if key == "" && preset.NeedsKey {
			return nil, Permanent(i18n.NewError("llm.err.noKey", cfg.Name))
		}
		return NewOpenAICompat(cfg.ID, cfg.Preset, cfg.BaseURL, key, preset.StructMode)
	case KindAnthropic:
		if key == "" {
			return nil, Permanent(i18n.NewError("llm.err.noKey", cfg.Name))
		}
		return NewAnthropic(cfg.ID, cfg.BaseURL, key), nil
	}
	if Kind(cfg.Kind).IsCLI() {
		p, err := NewCLI(cfg.ID, Kind(cfg.Kind), cfg.CLIPath)
		if err != nil {
			return nil, Permanent(err)
		}
		return p, nil
	}
	return nil, i18n.NewError("llm.err.unknownKind", cfg.Kind)
}

// className is a task class in the words of the Settings screen, in the language the
// message is shown in.
type className string

func (c className) String() string {
	switch string(c) {
	case ClassBulk, ClassQuality:
		return i18n.L("llm.class." + string(c))
	}
	return string(c)
}

// Route returns the provider+model configured for a class.
func (m *Manager) Route(ctx context.Context, class string) (Route, error) {
	var r Route
	v, err := m.config.GetSetting(ctx, model.SettingRoutingKey(class))
	if err != nil {
		if errors.Is(err, model.ErrNoSetting) {
			return r, Permanent(i18n.NewError("llm.err.noRoute", className(class)))
		}
		return r, err
	}
	if v == "" {
		return r, Permanent(i18n.NewError("llm.err.noRoute", className(class)))
	}
	if err := json.Unmarshal([]byte(v), &r); err != nil || r.ProviderID == "" {
		return Route{}, i18n.NewError("llm.err.badRoute", className(class))
	}
	return r, nil
}

// ValidClass reports whether class is a known task class. Every writer of a
// routing key validates through it, so no caller can store a key SetRoute
// would refuse.
func ValidClass(class string) bool { return slices.Contains(Classes, class) }

// HasRoute reports whether runner has a provider chosen for class. A runner
// without routes (tests) is taken to answer; a nil one never does. An error
// other than "none chosen" counts as chosen, so that it reaches the user.
func HasRoute(ctx context.Context, runner any, class string) bool {
	if runner == nil {
		return false
	}
	r, ok := runner.(interface {
		Route(ctx context.Context, class string) (Route, error)
	})
	if !ok {
		return true
	}
	_, err := r.Route(ctx, class)
	return err == nil || !IsPermanent(err)
}

// SetRoute stores the routing choice of a class.
func (m *Manager) SetRoute(ctx context.Context, class string, r Route) error {
	if !ValidClass(class) {
		return fmt.Errorf("unknown task class %q", class)
	}
	b, _ := json.Marshal(r)
	err := m.config.SetSetting(ctx, model.SettingRoutingKey(class), string(b))
	m.mu.Lock()
	m.gen++
	m.mu.Unlock()
	return err
}

// ClearRoute removes the routing choice of a class ("" = no route). It
// validates the class like SetRoute and writes the same key SetRoute writes.
func (m *Manager) ClearRoute(ctx context.Context, class string) error {
	if !ValidClass(class) {
		return fmt.Errorf("unknown task class %q", class)
	}
	err := m.config.SetSetting(ctx, model.SettingRoutingKey(class), "")
	m.mu.Lock()
	m.gen++
	m.mu.Unlock()
	return err
}

// CacheKey is sha256(task|prompt_version|provider|model|input), hex.
func CacheKey(task, promptVersion, providerID, model string, input []byte) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s|%s|%s|", task, promptVersion, providerID, model)
	h.Write(input)
	return hex.EncodeToString(h.Sum(nil))
}

// Run executes a task on the provider routed for its class.
func (m *Manager) Run(ctx context.Context, t Task, req Request) (Response, error) {
	rt, err := m.Route(ctx, t.Class)
	if err != nil {
		return Response{}, err
	}
	if req.Model == "" {
		req.Model = rt.Model
	}
	return m.RunOn(ctx, rt.ProviderID, t, req)
}

// RunOn executes a task on a specific provider.
func (m *Manager) RunOn(ctx context.Context, providerID string, t Task, req Request) (Response, error) {
	e, err := m.get(ctx, providerID)
	if err != nil {
		return Response{}, err
	}
	if req.Model == "" {
		req.Model = e.cfg.Model
	}
	if req.Timeout <= 0 {
		req.Timeout = 90 * time.Second
		if t.Class == ClassQuality {
			req.Timeout = 180 * time.Second
		}
	}

	key := CacheKey(t.Name, t.PromptVersion, providerID, req.Model, cacheInput(req))
	if !t.NoCache && !t.Fresh {
		// The same question twice at once is paid once: wait for the first answer.
		done, err := m.claim(ctx, key)
		if err != nil {
			return Response{}, err
		}
		defer done()
		if body, ok, err := m.cache.CacheGet(ctx, key); err == nil && ok {
			var cached Response
			if json.Unmarshal([]byte(body), &cached) == nil && (t.Keep == nil || t.Keep(cached.JSON)) {
				cached.Cached = true
				_ = m.usage.LogUsage(ctx, model.UsageRecord{ProviderID: providerID, Model: contract.FirstNonBlank(cached.Model, req.Model), Task: t.Name, OK: true, CacheHit: true})
				return cached, nil
			}
		}
	}

	resp, err := m.structured(ctx, e, t, req)
	if err != nil {
		return resp, err
	}
	if !t.NoCache {
		if b, err := json.Marshal(resp); err == nil {
			// The answer is paid for: keep it even when the app is closing.
			_ = m.cache.CachePut(context.WithoutCancel(ctx), key, t.Name, string(b))
		}
	}
	return resp, nil
}

// claim waits until no other call asks for key and takes it; the returned
// function gives it back.
func (m *Manager) claim(ctx context.Context, key string) (func(), error) {
	for {
		m.mu.Lock()
		busy, ok := m.running[key]
		if !ok {
			ch := make(chan struct{})
			m.running[key] = ch
			m.mu.Unlock()
			return func() {
				m.mu.Lock()
				delete(m.running, key)
				m.mu.Unlock()
				close(ch)
			}, nil
		}
		m.mu.Unlock()
		select {
		case <-busy:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func cacheInput(r Request) []byte {
	return []byte(r.System + "\x00" + r.User + "\x00" + string(r.Schema))
}

// structured runs the call and, for schema requests, extracts + validates
// the JSON with one repair retry.
func (m *Manager) structured(ctx context.Context, e *entry, t Task, req Request) (Response, error) {
	send := req
	if len(req.Schema) > 0 && !e.p.NativeSchema() {
		send.User = req.User + "\n\n" + SchemaInstruction(req.Schema)
	}
	resp, err := m.call(ctx, e, t, send)
	if err != nil {
		return resp, err
	}
	if len(req.Schema) == 0 {
		if resp.Truncated && strings.TrimSpace(resp.Text) == "" {
			return resp, PermanentItem(i18n.NewError("llm.err.truncated"))
		}
		return resp, nil
	}
	raw, verr := m.check(resp.Text, req.Schema, t)
	if verr == nil {
		resp.JSON = raw
		return resp, nil
	}
	// One repair attempt: show the model its answer and the problem.
	repair := send
	repair.User = send.User + "\n\nYour previous reply was rejected: " + verr.Error() +
		"\nPrevious reply:\n" + contract.Clip(resp.Text, 4000) + "\n\nReply again with ONLY the corrected JSON object."
	if resp.Truncated { // nothing to correct: it needs more room
		repair = send
		if repair.MaxTokens > 0 {
			repair.MaxTokens *= 2
		}
	}
	resp2, err := m.call(ctx, e, t, repair)
	if err != nil {
		return resp2, fmt.Errorf(i18n.L("llm.err.secondTry"), err)
	}
	raw, verr2 := m.check(resp2.Text, req.Schema, t)
	if verr2 != nil && resp2.Truncated {
		return resp2, PermanentItem(i18n.NewError("llm.err.truncated"))
	}
	if verr2 != nil {
		slog.Warn("invalid structured output after repair", "provider", resp2.Provider, "err", verr2)
		return resp2, PermanentItem(i18n.NewError("llm.err.unusable"))
	}
	resp2.JSON = raw
	resp2.Usage.In += resp.Usage.In
	resp2.Usage.Out += resp.Usage.Out
	return resp2, nil
}

func (m *Manager) check(text string, schema json.RawMessage, t Task) (json.RawMessage, error) {
	raw, err := ExtractJSON(text)
	if err != nil {
		return nil, err
	}
	raw = plainIntegers(raw)
	if err := ValidateSchema(schema, raw); err != nil {
		return nil, err
	}
	if t.Validate != nil {
		if err := t.Validate(raw); err != nil {
			return nil, err
		}
	}
	return raw, nil
}

// call performs one logical provider call with concurrency limiting,
// retries and usage logging. Every attempt is logged.
func (m *Manager) call(ctx context.Context, e *entry, t Task, req Request) (Response, error) {
	max := m.MaxAttempts
	if t.Attempts > 0 {
		max = t.Attempts
	}
	if max <= 0 {
		max = 1
	}
	var lastErr error
	for attempt := 1; attempt <= max; attempt++ {
		select {
		case e.sem <- struct{}{}:
		case <-ctx.Done():
			return Response{}, ctx.Err()
		}
		start := time.Now()
		resp, err := e.p.Complete(ctx, req)
		<-e.sem
		m.logCall(ctx, e, t, req, resp, err, time.Since(start))
		if err == nil {
			m.price(e, &resp)
			return resp, nil
		}
		lastErr = err
		if attempt == max || !isRetryable(err) {
			break
		}
		wait := backoff(attempt)
		var ae *APIError
		if errors.As(err, &ae) && ae.RetryAfter > 0 {
			wait = min(ae.RetryAfter, time.Minute)
		}
		if serr := m.Sleep(ctx, wait); serr != nil {
			return Response{}, serr
		}
	}
	return Response{}, lastErr
}

func backoff(attempt int) time.Duration {
	d := time.Second << (attempt - 1)
	if d > 20*time.Second {
		d = 20 * time.Second
	}
	jitter := 0.75 + rand.Float64()*0.5
	return time.Duration(float64(d) * jitter)
}

func (m *Manager) price(e *entry, r *Response) {
	if e.p.Kind().IsCLI() {
		r.CostKnown = false // subscription: quota, not dollars
		return
	}
	r.CostUSD, r.CostKnown = EstimateCost(e.cfg.Preset, r.Model, r.Usage)
}

func (m *Manager) logCall(ctx context.Context, e *entry, t Task, req Request, resp Response, err error, d time.Duration) {
	if e.cfg.ID == "" {
		return // a provider that is only tried has no row to count for
	}
	rec := model.UsageRecord{
		ProviderID: e.cfg.ID, Model: contract.FirstNonBlank(resp.Model, req.Model), Task: t.Name,
		TokensIn: resp.Usage.In, TokensOut: resp.Usage.Out, DurationMs: d.Milliseconds(), OK: err == nil,
	}
	if err == nil || resp.Usage != (Usage{}) { // a refusal is billed too
		var tmp Response = resp
		m.price(e, &tmp)
		rec.CostUSD, rec.CostKnown = tmp.CostUSD, tmp.CostKnown
	}
	if err != nil {
		rec.Error = contract.Clip(strings.TrimSpace(err.Error()), 500)
	}
	_ = m.usage.LogUsage(context.WithoutCancel(ctx), rec)
}

// testCall is the prompt of a connection test. It should fail fast: one attempt. The
// token limit leaves room for a model that reasons before it answers.
func testCall(mdl string) (Task, Request) {
	return Task{Name: "test", NoCache: true, Class: ClassBulk, Attempts: 1},
		Request{Model: mdl, User: "Reply with the single word OK.", MaxTokens: 1024, Timeout: 60 * time.Second}
}

// TestConfig is TestConnection for a provider as typed in the form, with nothing
// stored. quota is what the provider says is left.
func (m *Manager) TestConfig(ctx context.Context, cfg model.ProviderConfig, key string) (resp Response, quota string, err error) {
	p, err := m.build(cfg, key)
	if err != nil {
		return resp, "", err
	}
	t, req := testCall(cfg.Model)
	resp, err = m.structured(ctx, &entry{cfg: cfg, p: p, sem: make(chan struct{}, 1)}, t, req)
	if err == nil {
		quota = quotaOf(ctx, cfg, key)
	}
	return resp, quota, err
}

// TestConnection sends a tiny prompt to a provider (not cached) and returns
// the reply text. It exercises auth, base URL, model and the binary path.
func (m *Manager) TestConnection(ctx context.Context, providerID, modelOverride string) (Response, error) {
	e, err := m.get(ctx, providerID)
	if err != nil {
		return Response{}, err
	}
	t, req := testCall(contract.FirstNonBlank(modelOverride, e.cfg.Model))
	return m.RunOn(ctx, providerID, t, req)
}
