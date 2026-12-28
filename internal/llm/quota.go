package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// openCodeGoUsageURL is the documented OpenCode Go usage endpoint
// (opencode.ai/docs/go). A var so tests can point it at a fake server.
var openCodeGoUsageURL = "https://opencode.ai/inference/go/v1/usage"

// OpenCodeGoUsage fetches the plan's remaining-quota meters with the user's
// Go key and formats them as a short Turkish line, e.g.
// "Kota kullanımı: 5 saat %12 · hafta %40 · ay %20". Percentages are used
// shares; "(sınırda)" marks a rate-limited meter.
func OpenCodeGoUsage(ctx context.Context, hc *http.Client, key string) (string, error) {
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, openCodeGoUsageURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("User-Agent", UserAgent)
	res, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode != http.StatusOK {
		return "", &APIError{Status: res.StatusCode, Message: contract.Clip(strings.TrimSpace(string(body)), 200)}
	}
	type meter struct {
		Status  string `json:"status"`
		Percent *int   `json:"percent"`
	}
	var doc struct {
		Usage struct {
			Rolling meter `json:"rolling"`
			Weekly  meter `json:"weekly"`
			Monthly meter `json:"monthly"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", fmt.Errorf("usage: bad JSON: %w", err)
	}
	var parts []string
	for _, m := range []struct {
		label string
		m     meter
	}{{i18n.L("llm.quota.5h"), doc.Usage.Rolling}, {i18n.L("llm.quota.week"), doc.Usage.Weekly}, {i18n.L("llm.quota.month"), doc.Usage.Monthly}} {
		if m.m.Percent == nil {
			continue
		}
		p := fmt.Sprintf(i18n.L("llm.quota.meter"), m.label, *m.m.Percent)
		if m.m.Status == "rate-limited" {
			p += i18n.L("llm.quota.limited")
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return "", nil
	}
	return i18n.L("llm.quota.prefix", strings.Join(parts, " · ")), nil
}

// QuotaInfo returns a short quota line for providers whose plan exposes one
// (currently OpenCode Go); "" when not applicable or on any error, because
// it is only extra information next to a connection test.
func (m *Manager) QuotaInfo(ctx context.Context, providerID string) string {
	cfg, err := m.providers.Provider(ctx, providerID)
	if err != nil || cfg.Preset != "opencode_go" {
		return ""
	}
	key, err := m.keys.Get(providerID)
	if err != nil {
		return ""
	}
	return quotaOf(ctx, cfg, key)
}

func quotaOf(ctx context.Context, cfg model.ProviderConfig, key string) string {
	if cfg.Preset != "opencode_go" || key == "" {
		return ""
	}
	s, err := OpenCodeGoUsage(ctx, nil, key)
	if err != nil {
		return ""
	}
	return s
}
