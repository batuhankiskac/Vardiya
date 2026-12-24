package services

import (
	"context"
	"errors"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// SettingOnboardingDone marks the first-run wizard as finished or skipped.
const SettingOnboardingDone = "onboarding.done"

// AppService holds small app-level UI state: the first-run wizard flag and a
// key/value store for UI preferences (last screen, theme) that lives in the
// settings table so it travels with backups.
type AppService struct {
	store   *store.Store
	profile profile.File
	llm     *llm.Manager
	// OnLanguage is called after the UI language (i18n.SettingKey) is stored,
	// so Go-rendered text (tray menu) follows without a restart. Set from main.
	OnLanguage func(lang string)
}

// NewAppService binds the service.
func NewAppService(st *store.Store, pf profile.File, m *llm.Manager) *AppService {
	return &AppService{store: st, profile: pf, llm: m}
}

// OnboardingState tells the UI whether to show the first-run wizard.
type OnboardingState struct {
	Done        bool `json:"done"`
	HasProfile  bool `json:"hasProfile"`
	HasProvider bool `json:"hasProvider"` // a task route is configured
	Show        bool `json:"show"`
}

// Onboarding reports the wizard state. It shows only for a fresh setup: not
// finished before, no profile file and no provider routed for any task.
// Detected CLIs are added as providers automatically at startup, so a
// provider merely existing does not count as configured; a route does.
func (s *AppService) Onboarding(ctx context.Context) (OnboardingState, error) {
	var o OnboardingState
	if v, err := s.store.GetSetting(ctx, SettingOnboardingDone); err == nil && v == "1" {
		o.Done = true
	}
	o.HasProfile = s.profile.Exists()
	for _, class := range []string{llm.ClassBulk, llm.ClassQuality} {
		if r, err := s.llm.Route(ctx, class); err == nil && r.ProviderID != "" {
			o.HasProvider = true
		}
	}
	o.Show = !o.Done && !o.HasProfile && !o.HasProvider
	return o, nil
}

// SetOnboardingDone persists that the wizard was finished or skipped.
func (s *AppService) SetOnboardingDone(ctx context.Context, done bool) error {
	v := "0"
	if done {
		v = "1"
	}
	return s.store.SetSetting(ctx, SettingOnboardingDone, v)
}

// GetUIState reads a UI preference ("" when unset). Keys start with the UI
// prefix (model.SettingUIPrefix).
func (s *AppService) GetUIState(ctx context.Context, key string) (string, error) {
	if !strings.HasPrefix(key, model.SettingUIPrefix) {
		return "", i18n.Errorf("err.invalidKey")
	}
	v, err := s.store.GetSetting(ctx, key)
	if errors.Is(err, store.ErrNoSetting) {
		return "", nil
	}
	return v, err
}

// SetUIState stores a UI preference. Keys start with the UI prefix; the
// window geometry key is written only by the Go side.
func (s *AppService) SetUIState(ctx context.Context, key, value string) error {
	if !strings.HasPrefix(key, model.SettingUIPrefix) || key == model.SettingUIWindow || len(value) > 4096 {
		return i18n.Errorf("err.invalidKey")
	}
	if key == i18n.SettingKey && !i18n.Valid(value) {
		return i18n.Errorf("err.invalidLanguage")
	}
	if err := s.store.SetSetting(ctx, key, value); err != nil {
		return err
	}
	if key == i18n.SettingKey {
		i18n.SetCurrent(value) // before OnLanguage: callbacks may render text
		if s.OnLanguage != nil {
			s.OnLanguage(value)
		}
	}
	return nil
}

// PinOldInstallLanguage stores Turkish as the language of an install from
// before the English UI: a profile, but no stored language. After a database
// reset the language is missing as well, and the frontend writes back the one
// in use.
func PinOldInstallLanguage(ctx context.Context, st *store.Store, f profile.File, afterReset bool) {
	if v, _ := st.GetSetting(ctx, i18n.SettingKey); v == "" && !afterReset && f.Exists() {
		_ = st.SetSetting(ctx, i18n.SettingKey, i18n.TR)
	}
}
