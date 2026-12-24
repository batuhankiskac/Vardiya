package services

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/autopilot"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// autopilotTick is how often unfinished funnel work is picked up again
// (extraction finished in the background, budget reset at midnight).
const autopilotTick = 30 * time.Second

// EventAutopilotFinished is emitted with the trigger of a run when the run
// ends (internal/autopilot.Runner.Emit). Run returns after the run row is
// committed, so listeners can reload what the run wrote.
const EventAutopilotFinished = "autopilot:finished"

// AutopilotService serves Settings → Otomatik pilot and runs the funnel loop.
// The funnel itself lives in internal/autopilot.
type AutopilotService struct {
	runner *autopilot.Runner
	store  *store.Store

	mu  sync.Mutex
	ctx context.Context
}

// NewAutopilotService binds the service.
func NewAutopilotService(r *autopilot.Runner, st *store.Store) *AutopilotService {
	return &AutopilotService{runner: r, store: st, ctx: context.Background()}
}

// ServiceStartup resumes unfinished work shortly after launch and starts the
// periodic loop; both end with the application context.
func (s *AutopilotService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	go func() {
		select {
		case <-time.After(5 * time.Second):
		case <-ctx.Done():
			return
		}
		if s.runner.HasWork(ctx) {
			s.Kick("start")
		}
		s.runner.Loop(ctx, autopilotTick)
	}()
	return nil
}

func (s *AutopilotService) lifetime() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx
}

// Settings returns the stored autopilot settings.
func (s *AutopilotService) Settings(ctx context.Context) autopilot.Settings {
	return autopilot.LoadSettings(ctx, s.store)
}

// SaveSettings validates and stores the settings.
func (s *AutopilotService) SaveSettings(ctx context.Context, in autopilot.Settings) (autopilot.Settings, error) {
	return autopilot.SaveSettings(ctx, s.store, in, time.Now())
}

// Status returns today's budget usage, the funnel and the last run.
func (s *AutopilotService) Status(ctx context.Context) autopilot.Status {
	return s.runner.Status(ctx)
}

// Enabled reports the on/off switch.
func (s *AutopilotService) Enabled(ctx context.Context) bool {
	return autopilot.LoadSettings(ctx, s.store).Enabled
}

// Kick runs the funnel in the background (after a fetch, at startup, or from
// "Şimdi çalıştır"). Errors other than "already running" are logged.
func (s *AutopilotService) Kick(trigger string) {
	ctx := s.lifetime()
	go func() {
		if _, err := s.runner.Run(ctx, trigger); err != nil &&
			!errors.Is(err, autopilot.ErrRunning) && !errors.Is(err, autopilot.ErrDisabled) && !errors.Is(err, context.Canceled) {
			slog.Warn("autopilot run", "trigger", trigger, "err", err)
		}
	}()
}

// RunNow starts a manual run; it fails when the autopilot is off or already running.
func (s *AutopilotService) RunNow(ctx context.Context) error {
	if !s.Enabled(ctx) {
		return autopilot.ErrDisabled
	}
	if s.runner.Running() {
		return autopilot.ErrRunning
	}
	s.Kick("manual")
	return nil
}
