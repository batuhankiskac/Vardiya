// Package autopilot runs the "Otomatik pilot": after a fetch it takes only the
// NEW jobs through a cheap-to-expensive funnel (local filters, extraction,
// hard filters again, LLM rerank of the top K) under per-day call budgets and
// announces the good ones. It also assembles the "Bugün" screen and the
// weekly digest.
//
// Invariants:
//   - Off by default; nothing is queued for LLM work unless Settings.Enabled.
//   - Only jobs first seen after Settings.EnabledAt are considered, so turning
//     the autopilot on never processes the existing database.
//   - Budgets are counted when calls are reserved (before they run) per
//     local calendar day (Zone); unused reservations are refunded. A crash
//     therefore over-counts, never under-counts.
//   - All progress lives in SQLite (autopilot_jobs + job_queue), so a restart
//     resumes; every step is idempotent.
package autopilot

import (
	"context"
	"encoding/json"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// SettingKey is the settings-table key of Settings.
const SettingKey = "autopilot.settings"

// Settings are the user-tunable autopilot knobs.
type Settings struct {
	Enabled bool `json:"enabled"`
	// MaxExtractPerDay and MaxRerankPerDay cap LLM calls per local day.
	MaxExtractPerDay int `json:"maxExtractPerDay"`
	MaxRerankPerDay  int `json:"maxRerankPerDay"`
	// RerankTopK is the most jobs sent to the rerank in one run.
	RerankTopK int `json:"rerankTopK"`
	// Notify shows one notification per run that found suitable jobs.
	Notify bool `json:"notify"`
	// EnabledAt is when the autopilot was last switched on (TimeFormat); jobs
	// first seen before it are never touched. Set by SaveSettings, not the UI.
	EnabledAt string `json:"enabledAt"`
}

// DefaultSettings are conservative: a subscription quota or API bill should
// never be surprised.
func DefaultSettings() Settings {
	return Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true}
}

// LoadSettings reads the stored settings, filling gaps with defaults.
func LoadSettings(ctx context.Context, st *store.Store) Settings {
	s := DefaultSettings()
	if v, err := st.GetSetting(ctx, SettingKey); err == nil && v != "" {
		_ = json.Unmarshal([]byte(v), &s)
	}
	if s.MaxExtractPerDay < 0 || s.MaxExtractPerDay > 1000 {
		s.MaxExtractPerDay = 40
	}
	if s.MaxRerankPerDay < 0 || s.MaxRerankPerDay > 1000 {
		s.MaxRerankPerDay = 15
	}
	if s.RerankTopK < 1 || s.RerankTopK > 100 {
		s.RerankTopK = 10
	}
	return s
}

// SaveSettings validates and stores the settings. Switching the autopilot on
// stamps EnabledAt; the value sent by the caller is ignored.
func SaveSettings(ctx context.Context, st *store.Store, in Settings, now time.Time) (Settings, error) {
	if in.MaxExtractPerDay < 0 || in.MaxExtractPerDay > 1000 {
		return Settings{}, i18n.NewError("autopilot.err.extractLimit")
	}
	if in.MaxRerankPerDay < 0 || in.MaxRerankPerDay > 1000 {
		return Settings{}, i18n.NewError("autopilot.err.rerankLimit")
	}
	if in.RerankTopK < 1 || in.RerankTopK > 100 {
		return Settings{}, i18n.NewError("autopilot.err.topK")
	}
	prev := LoadSettings(ctx, st)
	in.EnabledAt = prev.EnabledAt
	if in.Enabled && (!prev.Enabled || in.EnabledAt == "") {
		in.EnabledAt = model.FormatTime(now)
	}
	b, _ := json.Marshal(in)
	if err := st.SetSetting(ctx, SettingKey, string(b)); err != nil {
		return Settings{}, err
	}
	return in, nil
}

// fixClock: switched on while the computer's clock was ahead, the autopilot
// would find no job until that day. It starts now instead.
func (s *Settings) fixClock(ctx context.Context, st *store.Store, now time.Time) error {
	at := model.FormatTime(now)
	if s.EnabledAt <= at {
		return nil
	}
	s.EnabledAt = at
	b, _ := json.Marshal(s)
	return st.SetSetting(ctx, SettingKey, string(b))
}
