package services

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/programs"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// SettingBackground is the settings key of "Arka planda çalış" ("1" = on).
const SettingBackground = "app.background"

// TrackerCheckInterval is how often deadlines and next actions are re-checked.
// Each background loop has its own interval constant so changing one loop's
// rhythm never silently changes another's.
const TrackerCheckInterval = time.Hour

// TrackerService serves the Takip screen, the inbox tracking box and the
// notification loop.
type TrackerService struct {
	store *store.Store
	// Send shows a native notification; set from main once the notification
	// service exists. Nil disables notifications.
	Send func(tracker.Notice) error
	// Profile loads the user profile (set by main; nil in tests).
	Profile func() (*profile.Profile, error)
}

// NewTrackerService binds the service.
func NewTrackerService(st *store.Store) *TrackerService { return &TrackerService{store: st} }

// ServiceStartup starts the notification loop: one check shortly after launch,
// then hourly. The loop ends with the application context.
func (s *TrackerService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go func() {
		select {
		case <-time.After(10 * time.Second):
		case <-ctx.Done():
			return
		}
		tick := time.NewTicker(TrackerCheckInterval)
		defer tick.Stop()
		for {
			s.check(ctx)
			select {
			case <-tick.C:
			case <-ctx.Done():
				return
			}
		}
	}()
	return nil
}

func (s *TrackerService) check(ctx context.Context) {
	if s.Send == nil {
		return
	}
	c := &tracker.Checker{Store: s.store, Send: s.Send}
	if _, err := c.Run(ctx); err != nil {
		slog.Warn("tracker notifications", "err", err)
	}
}

// ListTracked returns the jobs for the board and table.
func (s *TrackerService) ListTracked(ctx context.Context) ([]model.TrackedJob, error) {
	return s.store.ListTracked(ctx)
}

// GetTracking returns notes, next action, contact, deadline and state history.
func (s *TrackerService) GetTracking(ctx context.Context, id int64) (model.TrackingInfo, error) {
	return s.store.GetTracking(ctx, id)
}

// SaveTracking stores the editable tracking fields of a job.
func (s *TrackerService) SaveTracking(ctx context.Context, id int64, u model.TrackingUpdate) error {
	if err := s.store.SaveTracking(ctx, id, u); err != nil {
		return err
	}
	recheck(ctx, s.store, s.Profile) // the deadline is one of the hard filters
	return nil
}

// Deadlines returns upcoming deadlines and next actions grouped by urgency.
func (s *TrackerService) Deadlines(ctx context.Context) (model.DeadlineGroups, error) {
	jobs, err := s.store.ListTracked(ctx)
	if err != nil {
		return model.DeadlineGroups{}, err
	}
	return tracker.Group(tracker.Items(jobs), time.Now()), nil
}

// WeeklySummary counts this week's (Monday start) applications and responses.
func (s *TrackerService) WeeklySummary(ctx context.Context) (model.WeeklySummary, error) {
	return s.store.WeeklySummary(ctx, model.FormatTime(tracker.WeekStart(time.Now())))
}

// BackgroundEnabled reports whether closing the window keeps the app in the tray.
func (s *TrackerService) BackgroundEnabled(ctx context.Context) bool {
	v, _ := s.store.GetSetting(ctx, SettingBackground)
	return strings.TrimSpace(v) == "1"
}

// SetBackgroundEnabled stores the "Arka planda çalış" setting.
func (s *TrackerService) SetBackgroundEnabled(ctx context.Context, on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	return s.store.SetSetting(ctx, SettingBackground, v)
}

// calendarEvents collects deadline/next-action events plus the open/close
// dates of tracked talent-program windows.
func (s *TrackerService) calendarEvents(ctx context.Context) ([]tracker.CalendarEvent, error) {
	jobs, err := s.store.ListTracked(ctx)
	if err != nil {
		return nil, err
	}
	events := tracker.EventsFromJobs(jobs)
	repo := &programs.Repo{DB: s.store.DB()}
	tracked, err := repo.TrackedPrograms(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for _, it := range tracked {
		w := programs.NextWindow(it.Program, now)
		following := programs.FollowingWindow(it.Program, w, now)
		seen := programs.SeenOpen(it.Program, it.Tracking, now)
		if following.Open != "" {
			seen = programs.FollowingSeen(w, following, it.Tracking, now)
			w = following // the one before has begun and has no last day: nothing to note
		}
		label := it.Program.Company + " — " + it.Program.Name
		conf := ""
		if w.Confidence != programs.Verified {
			conf = " " + i18n.L("programs.estimated")
		}
		addDay := func(uidSuffix, date, summary, desc string) {
			if date == "" {
				return
			}
			d, err := time.ParseInLocation(programs.DateLayout, date, time.UTC)
			if err != nil {
				return
			}
			events = append(events, tracker.CalendarEvent{
				UID:         fmt.Sprintf("vardiya-program-%d-%s@vardiya", it.Program.ID, uidSuffix),
				Start:       d,
				AllDay:      true,
				Summary:     summary + conf, // calendars show only this
				Description: desc + conf,
			})
		}
		if w.StateAt(now) != programs.StateUpcoming || !seen { // else its page has opened early
			addDay("open", w.Open, i18n.L("svc.programOpening", label), i18n.L("svc.programWindowOpens"))
		}
		addDay("close", w.Close, i18n.L("tracker.ics.deadline", label), i18n.L("svc.programWindowCloses"))
	}
	return events, nil
}

// ExportCalendar writes deadlines, next actions and tracked program windows
// as an RFC 5545 .ics file where the user chooses. Path is empty when the
// dialog is cancelled. Nothing is sent anywhere.
func (s *TrackerService) ExportCalendar(ctx context.Context) (model.CalendarExport, error) {
	app := application.Get()
	if app == nil {
		return model.CalendarExport{}, i18n.NewError("svc.theAppIsNotReady")
	}
	now := time.Now()
	events, err := s.calendarEvents(ctx)
	if err != nil {
		return model.CalendarExport{}, err
	}
	body := tracker.BuildICS(events, now)
	dest, err := app.Dialog.SaveFile().
		SetMessage(i18n.L("svc.saveCalendar")).
		SetFilename("vardiya-takvimi-"+now.Format("2006-01-02")+".ics").
		AddFilter("iCalendar", "*.ics").
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return model.CalendarExport{}, err
	}
	if dest == "" {
		return model.CalendarExport{Events: len(events)}, nil
	}
	if !strings.EqualFold(filepath.Ext(dest), ".ics") {
		dest += ".ics"
	}
	if err := os.WriteFile(dest, []byte(body), 0o644); err != nil {
		return model.CalendarExport{}, err
	}
	return model.CalendarExport{Path: dest, Bytes: len(body), Events: len(events)}, nil
}
