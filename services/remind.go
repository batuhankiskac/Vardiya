package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/remind"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// EventRemindOpen is emitted when the user clicks a reminder notification; the
// UI switches to the inbox and opens that job (App.tsx, useRemindOpen).
const EventRemindOpen = "remind:open"

// RemindOpen is the payload of EventRemindOpen.
type RemindOpen struct {
	JobID int64           `json:"jobId"`
	Title string          `json:"title"`
	State model.UserState `json:"state"`
}

// SettingRemind is the settings key holding remind.Config as JSON.
const SettingRemind = "remind.config"

// RemindTick is how often due reminders are looked for (1 h leads need minute accuracy).
const RemindTick = time.Minute

// Notifier is the part of the Wails notification service the reminders use.
type Notifier interface {
	CheckNotificationAuthorization() (bool, error)
	RequestNotificationAuthorization() (bool, error)
	SendNotification(notifications.NotificationOptions) error
}

// PermissionInfo is the notification permission as Settings shows it.
type PermissionInfo struct {
	// Supported is false when native notifications cannot start (macOS outside an .app bundle).
	Supported bool   `json:"supported"`
	Granted   bool   `json:"granted"`
	Message   string `json:"message"`
}

// RemindService runs the reminder scheduler and serves the Hatırlatmalar settings.
type RemindService struct {
	store *store.Store
	// Notifier is nil when notifications are unsupported.
	Notifier Notifier
	// Show brings the main window to the front (set from main).
	Show func()
	// Emit sends EventRemindOpen to the UI (set from main once the app exists).
	Emit func(RemindOpen)
	// OnToday receives today's reminder count after every tick (tray label).
	OnToday func(int)

	mu    sync.Mutex
	today int
}

// NewRemindService binds the service.
func NewRemindService(st *store.Store) *RemindService { return &RemindService{store: st} }

// ServiceStartup starts the scheduler: a first tick shortly after launch
// (delivers what was missed while the app was closed), then every minute.
func (s *RemindService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go func() {
		select {
		case <-time.After(5 * time.Second):
		case <-ctx.Done():
			return
		}
		tick := time.NewTicker(RemindTick)
		defer tick.Stop()
		for {
			s.tick(ctx)
			select {
			case <-tick.C:
			case <-ctx.Done():
				return
			}
		}
	}()
	return nil
}

func (s *RemindService) scheduler() *remind.Scheduler {
	return &remind.Scheduler{
		Store:  s.store,
		Config: s.loadConfig,
		Send:   s.send,
		Lang:   s.lang,
	}
}

func (s *RemindService) tick(ctx context.Context) {
	_, today, err := s.scheduler().Tick(ctx)
	if err != nil {
		slog.Warn("reminders", "err", err)
		// The count does not depend on whether a notification could be shown.
		if today, err = s.TodayCount(ctx); err != nil {
			return
		}
	}
	s.setToday(today)
}

func (s *RemindService) setToday(n int) {
	s.mu.Lock()
	s.today = n
	s.mu.Unlock()
	if s.OnToday != nil {
		s.OnToday(n)
	}
}

// lang is the UI language for notification texts and messages shown in Settings.
func (s *RemindService) lang(ctx context.Context) string { return i18n.FromSettings(ctx, s.store) }

func (s *RemindService) send(c remind.Candidate) error {
	if s.Notifier == nil {
		return errors.New(i18n.T(s.lang(context.Background()), "remind.err.unsupported"))
	}
	return s.Notifier.SendNotification(notifications.NotificationOptions{
		ID: c.Key, Title: c.Title, Body: c.Body,
		Data: map[string]interface{}{"jobId": c.JobID},
	})
}

func (s *RemindService) loadConfig(ctx context.Context) remind.Config {
	cfg := remind.DefaultConfig()
	if v, err := s.store.GetSetting(ctx, SettingRemind); err == nil && v != "" {
		var stored remind.Config
		if json.Unmarshal([]byte(v), &stored) == nil && stored.Valid() {
			cfg = stored
		}
	}
	return cfg
}

// Quiet reports whether the user's quiet hours run now. The other senders of
// notifications (autopilot, watchlist, programs) wait for their end too.
//
//wails:ignore
func (s *RemindService) Quiet() bool { return s.loadConfig(context.Background()).InQuiet(time.Now()) }

// Config returns the reminder preferences (defaults when never saved).
func (s *RemindService) Config(ctx context.Context) remind.Config { return s.loadConfig(ctx) }

// SaveConfig stores the reminder preferences and re-evaluates today's count.
func (s *RemindService) SaveConfig(ctx context.Context, c remind.Config) error {
	if !c.Valid() {
		return errors.New(i18n.T(s.lang(ctx), "remind.err.quietFormat"))
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return s.store.SetSetting(ctx, SettingRemind, string(b))
}

// TodayCount is the number of reminders for today (deadlines, next steps, follow-ups).
func (s *RemindService) TodayCount(ctx context.Context) (int, error) {
	jobs, err := s.store.ListTracked(ctx)
	if err != nil {
		return 0, err
	}
	return remind.TodayCount(jobs, time.Now(), s.loadConfig(ctx)), nil
}

// Permission reports the notification permission state.
func (s *RemindService) Permission() PermissionInfo {
	lang := s.lang(context.Background())
	if s.Notifier == nil {
		return PermissionInfo{Message: i18n.T(lang, "remind.perm.disabled")}
	}
	ok, err := s.Notifier.CheckNotificationAuthorization()
	if err != nil {
		return PermissionInfo{Supported: true, Message: i18n.T(lang, "remind.perm.unreadable", err.Error())}
	}
	if ok {
		return PermissionInfo{Supported: true, Granted: true, Message: i18n.T(lang, "remind.perm.granted")}
	}
	return PermissionInfo{Supported: true, Message: i18n.T(lang, "remind.perm.missing")}
}

// RequestPermission asks the OS for notification permission and returns the new state.
func (s *RemindService) RequestPermission() (PermissionInfo, error) {
	if s.Notifier == nil {
		return s.Permission(), errors.New(i18n.T(s.lang(context.Background()), "remind.err.unsupported"))
	}
	if _, err := s.Notifier.RequestNotificationAuthorization(); err != nil {
		return s.Permission(), err
	}
	return s.Permission(), nil
}

// SendTest shows a test notification (ignores quiet hours and switches).
func (s *RemindService) SendTest() error {
	lang := s.lang(context.Background())
	if s.Notifier == nil {
		return errors.New(i18n.T(lang, "remind.err.unsupported"))
	}
	ok, err := s.Notifier.CheckNotificationAuthorization()
	if err == nil && !ok {
		return errors.New(i18n.T(lang, "remind.err.noPermission"))
	}
	return s.Notifier.SendNotification(notifications.NotificationOptions{
		ID:    fmt.Sprintf("remind:test:%d", time.Now().UnixNano()),
		Title: i18n.T(lang, "remind.test.title"),
		Body:  i18n.T(lang, "remind.test.body"),
	})
}

var keyJobID = regexp.MustCompile(`^(?:remind:[a-z]+|followup):(\d+):`)

// HandleResponse is called when the user clicks a notification: focus the
// window and open the job the reminder is about.
//
//wails:ignore
func (s *RemindService) HandleResponse(r notifications.NotificationResult) {
	if r.Error != nil {
		return
	}
	id := jobIDFromResponse(r.Response)
	if s.Show != nil {
		s.Show()
	}
	if id == 0 || s.Emit == nil {
		return
	}
	ctx := context.Background()
	jobs, err := s.store.ListTracked(ctx)
	if err != nil {
		return
	}
	for _, j := range jobs {
		if j.ID == id {
			s.Emit(RemindOpen{JobID: j.ID, Title: j.Title, State: j.State})
			return
		}
	}
}

func jobIDFromResponse(r notifications.NotificationResponse) int64 {
	if v, ok := r.UserInfo["jobId"]; ok {
		switch n := v.(type) {
		case float64:
			return int64(n)
		case int64:
			return n
		case int:
			return int64(n)
		case string:
			if id, err := strconv.ParseInt(n, 10, 64); err == nil {
				return id
			}
		}
	}
	if m := keyJobID.FindStringSubmatch(r.ID); m != nil {
		id, _ := strconv.ParseInt(m[1], 10, 64)
		return id
	}
	return 0
}
