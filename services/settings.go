package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// SettingsService serves the Settings screen: LLM providers, keys (in the OS
// keychain, never returned to the UI), routing and usage.
type SettingsService struct {
	store *store.Store
	llm   *llm.Manager
}

// NewSettingsService binds the service.
func NewSettingsService(st *store.Store, m *llm.Manager) *SettingsService {
	return &SettingsService{store: st, llm: m}
}

// ServiceStartup adds a provider entry for every CLI found on this machine
// (once; deleting it keeps it deleted).
func (s *SettingsService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	existing, err := s.store.Providers(ctx)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, p := range existing {
		have[p.ID] = true
	}
	for _, info := range llm.DetectCLIs() {
		id := info.Preset
		if !info.Found || have[id] {
			continue
		}
		if v, _ := s.store.GetSetting(ctx, "cli.dismissed."+id); v == "1" {
			continue
		}
		pr, _ := llm.PresetByID(info.Preset)
		cfg := model.ProviderConfig{ID: id, Name: pr.Name, Kind: string(pr.Kind), Preset: pr.ID, Model: pr.DefaultModel}
		if err := s.store.SaveProvider(ctx, cfg); err != nil {
			slog.Warn("add CLI provider", "id", id, "err", err)
		}
	}
	return nil
}

// ProviderView is a provider as the UI sees it (no secrets).
type ProviderView struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	Preset         string `json:"preset"`
	BaseURL        string `json:"baseUrl"`
	Model          string `json:"model"`
	CLIPath        string `json:"cliPath"`
	MaxConcurrency int    `json:"maxConcurrency"`
	IsCLI          bool   `json:"isCli"`
	HasKey         bool   `json:"hasKey"` // a key is stored in the keychain
	NeedsKey       bool   `json:"needsKey"`
	Installed      bool   `json:"installed"` // CLIs: binary found
	Notice         string `json:"notice"`
}

// SettingsSnapshot is everything the Settings screen shows.
type SettingsSnapshot struct {
	Providers          []ProviderView    `json:"providers"`
	Presets            []llm.Preset      `json:"presets"` // sorted by group
	PresetGroups       []llm.PresetGroup `json:"presetGroups,omitempty"`
	CLIs               []llm.CLIInfo     `json:"clis"`
	Bulk               llm.Route         `json:"bulk"`
	Quality            llm.Route         `json:"quality"`
	SubscriptionNotice string            `json:"subscriptionNotice"`
}

// Snapshot returns providers, presets, detected CLIs and the routing.
func (s *SettingsService) Snapshot(ctx context.Context) (SettingsSnapshot, error) {
	snap := SettingsSnapshot{Presets: llm.LocalizedPresets(), PresetGroups: llm.LocalizedPresetGroups(), CLIs: llm.DetectCLIs(), SubscriptionNotice: llm.SubscriptionNotice(), Providers: []ProviderView{}}
	provs, err := s.store.Providers(ctx)
	if err != nil {
		return snap, err
	}
	for _, p := range provs {
		v := ProviderView{ID: p.ID, Name: llm.ProviderName(p), Kind: p.Kind, Preset: p.Preset, BaseURL: p.BaseURL, Model: p.Model,
			CLIPath: p.CLIPath, MaxConcurrency: p.MaxConcurrency, IsCLI: llm.Kind(p.Kind).IsCLI()}
		pr, _ := llm.PresetByID(p.Preset)
		v.NeedsKey = !v.IsCLI && !pr.Local && (pr.NeedsKey || llm.Kind(p.Kind) == llm.KindAnthropic || p.Preset == "")
		if _, kerr := s.llm.Keys().Get(p.ID); kerr == nil {
			v.HasKey = true
		}
		if v.IsCLI {
			_, v.Installed = llm.FindBinary(llm.CLIBinary(llm.Kind(p.Kind)), p.CLIPath)
			v.Notice = llm.SubscriptionNotice()
		}
		snap.Providers = append(snap.Providers, v)
	}
	snap.Bulk, _ = s.llm.Route(ctx, llm.ClassBulk)
	snap.Quality, _ = s.llm.Route(ctx, llm.ClassQuality)
	return snap, nil
}

func newID(prefix string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return prefix + "-" + hex.EncodeToString(b[:])
}

// cleanProvider trims and checks what the form holds.
func cleanProvider(cfg model.ProviderConfig) (model.ProviderConfig, error) {
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.BaseURL = strings.TrimSpace(cfg.BaseURL)
	cfg.Model = strings.TrimSpace(cfg.Model)
	if cfg.Name == "" {
		return cfg, i18n.NewError("svc.theProviderNameCannotBe")
	}
	switch llm.Kind(cfg.Kind) {
	case llm.KindOpenAI:
		if cfg.BaseURL == "" {
			return cfg, i18n.NewError("svc.aBaseUrlIsRequired")
		}
	case llm.KindAnthropic:
	default:
		if !llm.Kind(cfg.Kind).IsCLI() {
			return cfg, i18n.NewError("svc.unknownProviderKind", cfg.Kind)
		}
	}
	if cfg.MaxConcurrency < 0 || cfg.MaxConcurrency > 16 {
		return cfg, i18n.NewError("svc.concurrencyMustBeBetween0")
	}
	return cfg, nil
}

// SaveProvider creates (empty ID) or updates a provider. A non-empty apiKey is
// stored in the OS keychain; an empty one leaves the stored key untouched, and is
// refused when the address now points to another server (SEC-7).
func (s *SettingsService) SaveProvider(ctx context.Context, cfg model.ProviderConfig, apiKey string) (model.ProviderConfig, error) {
	cfg, err := cleanProvider(cfg)
	if err != nil {
		return cfg, err
	}
	if cfg.ID == "" {
		prefix := cfg.Preset
		if prefix == "" {
			prefix = "custom"
		}
		cfg.ID = newID(prefix)
	}
	// Remember the previous row so a keychain failure below can be compensated:
	// a save the UI was told failed must leave no partial state behind.
	prev, prevErr := s.store.Provider(ctx, cfg.ID)
	if prevErr != nil && !errors.Is(prevErr, store.ErrNotFound) {
		return cfg, prevErr
	}
	if prevErr == nil && !llm.Kind(cfg.Kind).IsCLI() && strings.TrimSpace(apiKey) == "" && !sameServer(prev, cfg) {
		if _, err := s.llm.Keys().Get(cfg.ID); !errors.Is(err, llm.ErrNoKey) {
			return cfg, i18n.NewError("svc.addressChangedEnterKey")
		}
	}
	if prevErr == nil && strings.TrimSpace(apiKey) != "" {
		// A background call between the two writes below must not take the old key to the
		// new address: it gets this instance, which is the old one of both.
		_, _ = s.llm.Provider(ctx, cfg.ID)
	}
	if err := s.store.SaveProvider(ctx, cfg); err != nil {
		return cfg, err
	}
	if k := strings.TrimSpace(apiKey); k != "" {
		if err := s.llm.Keys().Set(cfg.ID, k); err != nil {
			keyErr := fmt.Errorf(i18n.L("svc.couldNotWriteTheKey"), err)
			// Roll back the committed row (restore the previous config, or drop
			// the newly inserted one) and forget any cached provider built from
			// it, so the DB and the manager never disagree with the UI.
			var rbErr error
			if errors.Is(prevErr, store.ErrNotFound) {
				rbErr = s.store.DeleteProvider(ctx, cfg.ID)
			} else {
				rbErr = s.store.SaveProvider(ctx, prev)
			}
			s.llm.Invalidate(cfg.ID)
			if rbErr != nil {
				return cfg, errors.Join(keyErr, rbErr)
			}
			return cfg, keyErr
		}
	}
	s.llm.Invalidate(cfg.ID)
	if prevErr == nil && prev.Model != cfg.Model {
		// Choosing a provider for a task copies its model: the copy follows, or the
		// tasks would go on asking for the replaced one.
		for _, class := range llm.Classes {
			if r, err := s.llm.Route(ctx, class); err == nil && r.ProviderID == cfg.ID && r.Model == prev.Model {
				r.Model = cfg.Model
				if err := s.llm.SetRoute(ctx, class, r); err != nil {
					return cfg, err
				}
			}
		}
	}
	return cfg, nil
}

// sameServer reports whether both configs send the key to the same scheme and
// host. An address that cannot be read only equals itself.
func sameServer(a, b model.ProviderConfig) bool {
	origin := func(c model.ProviderConfig) string {
		if c.BaseURL == "" && llm.Kind(c.Kind) == llm.KindAnthropic {
			return "https://api.anthropic.com"
		}
		u, err := url.Parse(c.BaseURL)
		if err != nil || u.Host == "" {
			return c.BaseURL
		}
		scheme, host := strings.ToLower(u.Scheme), strings.ToLower(u.Host)
		if scheme == "https" {
			host = strings.TrimSuffix(host, ":443")
		}
		return scheme + "://" + host
	}
	return origin(a) == origin(b)
}

// ClearAPIKey removes the stored key of a provider.
func (s *SettingsService) ClearAPIKey(ctx context.Context, id string) error {
	err := s.llm.Keys().Delete(id)
	s.llm.Invalidate(id) // after the delete, or a call in between keeps the old key
	return err
}

// DeleteProvider removes a provider, its key and any routing pointing to it.
func (s *SettingsService) DeleteProvider(ctx context.Context, id string) error {
	// Remove the secret first: when the keychain refuses, nothing has been
	// committed yet and the UI can retry the whole delete. Reporting success
	// while the API key is still stored would strand the secret with no
	// provider left to clear it from.
	if err := s.llm.Keys().Delete(id); err != nil {
		return err
	}
	if err := s.store.DeleteProvider(ctx, id); err != nil {
		return err
	}
	s.llm.Invalidate(id)
	var errs []error
	for _, class := range llm.Classes {
		if r, err := s.llm.Route(ctx, class); err == nil && r.ProviderID == id {
			// ClearRoute validates the class and writes the same key
			// SetRoute writes; going through the manager keeps the routing
			// key format and its validation in one place.
			if err := s.llm.ClearRoute(ctx, class); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if m := match.LoadSettings(ctx, s.store); m.Embedding.ProviderID == id {
		m.Embedding = match.DefaultSettings().Embedding
		if err := match.SaveSettings(ctx, s.store, m); err != nil {
			errs = append(errs, err)
		}
	}
	if err := s.store.SetSetting(ctx, "cli.dismissed."+id, "1"); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// TestResult is the outcome of "Bağlantıyı test et".
type TestResult struct {
	OK        bool   `json:"ok"`
	Message   string `json:"message"`
	LatencyMs int64  `json:"latencyMs"`
}

// TestProvider sends a tiny prompt to the saved provider. The model argument
// overrides the saved default (the form may hold an unsaved value).
func (s *SettingsService) TestProvider(ctx context.Context, id, modelName string) TestResult {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	start := time.Now()
	resp, err := s.llm.TestConnection(ctx, id, modelName)
	took := time.Since(start)
	quota := ""
	if err == nil {
		quota = s.llm.QuotaInfo(ctx, id)
	}
	return testResult(resp, quota, err, took)
}

func testResult(resp llm.Response, quota string, err error, took time.Duration) TestResult {
	r := TestResult{LatencyMs: took.Milliseconds()}
	if err != nil {
		r.Message = err.Error()
		return r
	}
	r.OK = true
	r.Message = i18n.L("svc.connectionOK", strings.TrimSpace(clipText(resp.Text, 80)))
	if quota != "" {
		r.Message += " — " + quota
	}
	return r
}

// TryProvider tests a provider as typed in the form and stores nothing. Without a
// typed key it uses the stored one, which goes to no other server (as SaveProvider).
func (s *SettingsService) TryProvider(ctx context.Context, cfg model.ProviderConfig, apiKey string) TestResult {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cfg, err := cleanProvider(cfg)
	key := strings.TrimSpace(apiKey)
	if err == nil && key == "" && cfg.ID != "" && !llm.Kind(cfg.Kind).IsCLI() {
		key, err = s.storedKey(ctx, cfg)
	}
	if err != nil {
		return TestResult{Message: err.Error()}
	}
	start := time.Now()
	resp, quota, err := s.llm.TestConfig(ctx, cfg, key)
	return testResult(resp, quota, err, time.Since(start))
}

// storedKey returns the key of a saved provider ("" = none) for a call to cfg.
func (s *SettingsService) storedKey(ctx context.Context, cfg model.ProviderConfig) (string, error) {
	prev, err := s.store.Provider(ctx, cfg.ID) // no other entry of the keychain
	if err != nil {
		return "", err
	}
	key, err := s.llm.Keys().Get(cfg.ID)
	if errors.Is(err, llm.ErrNoKey) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !sameServer(prev, cfg) {
		return "", i18n.NewError("svc.addressChangedEnterKey")
	}
	return key, nil
}

func clipText(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// SetRoute chooses the provider and model for a task class ("bulk" | "quality").
func (s *SettingsService) SetRoute(ctx context.Context, class, providerID, modelName string) error {
	if providerID == "" { // "not selected": back to working without a provider
		return s.llm.ClearRoute(ctx, class)
	}
	if _, err := s.store.Provider(ctx, providerID); err != nil {
		return i18n.NewError("svc.providerNotFound")
	}
	return s.llm.SetRoute(ctx, class, llm.Route{ProviderID: providerID, Model: strings.TrimSpace(modelName)})
}

// Usage returns calls, tokens and estimated cost per provider and model.
func (s *SettingsService) Usage(ctx context.Context) ([]model.UsageSummary, error) {
	return s.store.UsageSummary(ctx)
}
