package services

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/update"
)

// EventUpdateAvailable carries update.Result when a newer release exists.
const EventUpdateAvailable = "update:available"

const (
	settingUpdateAuto = "update.auto"       // "0" = off; anything else = on
	settingUpdateLast = "update.last_check" // RFC3339 of the last automatic check
	updateInterval    = 20 * time.Hour      // "once a day", also when the app starts a little earlier than yesterday
)

// UpdateService checks GitHub for a newer release. It never downloads.
type UpdateService struct {
	store   *store.Store
	version string
	// Endpoint overrides update.LatestURL (tests).
	Endpoint string
	// Emit sends EventUpdateAvailable (set from main once the app exists).
	Emit func(update.Result)
	// OpenURL opens a page in the system browser.
	OpenURL func(string) error

	mu   sync.Mutex
	last update.Result
}

// NewUpdateService binds the service.
func NewUpdateService(st *store.Store, version string) *UpdateService {
	return &UpdateService{store: st, version: version, Endpoint: update.LatestURL}
}

// ServiceStartup runs the automatic check at most once a day.
func (s *UpdateService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go func() {
		select {
		case <-time.After(15 * time.Second):
		case <-ctx.Done():
			return
		}
		s.autoCheck(ctx)
	}()
	return nil
}

func (s *UpdateService) autoCheck(ctx context.Context) {
	if !s.AutoEnabled(ctx) {
		return
	}
	if v, err := s.store.GetSetting(ctx, settingUpdateLast); err == nil {
		if t, err := time.Parse(time.RFC3339, v); err == nil && time.Since(t).Abs() < updateInterval {
			return
		}
	}
	res := s.run(ctx)
	if res.Status == update.StatusUnavailable {
		return // offline: the next start asks again
	}
	_ = s.store.SetSetting(ctx, settingUpdateLast, time.Now().UTC().Format(time.RFC3339))
	if res.Status == update.StatusAvailable && s.Emit != nil {
		s.Emit(res)
	}
}

func (s *UpdateService) run(ctx context.Context) update.Result {
	res := update.Check(ctx, nil, s.Endpoint, s.version, time.Now())
	if res.Status == update.StatusUnavailable {
		slog.Info("update check unavailable")
	}
	s.mu.Lock()
	if res.Status != update.StatusUnavailable || s.last.Status != update.StatusAvailable {
		s.last = res // offline now: the release found before is still there
	}
	s.mu.Unlock()
	return res
}

// Check runs a check now ("Güncellemeleri denetle").
func (s *UpdateService) Check(ctx context.Context) update.Result { return s.run(ctx) }

// Latest returns the result of the last check (empty Status before any check).
func (s *UpdateService) Latest() update.Result {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// AutoEnabled reports whether the daily automatic check is on (default on).
func (s *UpdateService) AutoEnabled(ctx context.Context) bool {
	v, _ := s.store.GetSetting(ctx, settingUpdateAuto)
	return v != "0"
}

// SetAutoEnabled turns the daily automatic check on or off.
func (s *UpdateService) SetAutoEnabled(ctx context.Context, on bool) error {
	v := "1"
	if !on {
		v = "0"
	}
	return s.store.SetSetting(ctx, settingUpdateAuto, v)
}

// OpenRelease opens the release page of the last found update in the browser.
func (s *UpdateService) OpenRelease() error {
	r := s.Latest()
	lang := i18n.FromSettings(context.Background(), s.store)
	if r.URL == "" || !update.SafeReleaseURL(r.URL) {
		return errors.New(i18n.T(lang, "update.err.noReleasePage"))
	}
	if s.OpenURL == nil {
		return errors.New(i18n.T(lang, "update.err.noBrowser"))
	}
	return s.OpenURL(r.URL)
}
