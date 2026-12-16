package services

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// EventCollectProgress carries model.FetchProgress while a fetch runs.
const EventCollectProgress = "collect:progress"

// SourceService serves the Sources screen and starts fetches. Fetches run in
// the background on the service's lifetime context (cancelled at shutdown);
// the UI follows them through EventCollectProgress.
type SourceService struct {
	store     *store.Store
	collector *collect.Collector

	mu  sync.Mutex
	ctx context.Context
}

// NewSourceService binds the service to a store and collector.
func NewSourceService(st *store.Store, c *collect.Collector) *SourceService {
	return &SourceService{store: st, collector: c, ctx: context.Background()}
}

// ServiceStartup keeps the app lifetime context and, on a fresh database,
// starts a first fetch so the inbox is not empty on first launch.
func (s *SourceService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	if st, err := s.store.Stats(ctx); err == nil && st.Jobs == 0 {
		_ = s.FetchAll()
	}
	return nil
}

func (s *SourceService) lifetime() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx
}

// ListSources returns every curated company with job counts and fetch health.
func (s *SourceService) ListSources(ctx context.Context) ([]model.SourceStatus, error) {
	return s.store.SourceStatuses(ctx)
}

// Progress returns the state of the current or last fetch run.
func (s *SourceService) Progress() model.FetchProgress {
	return s.collector.Progress()
}

// ErrFetchRunning is returned when a fetch is already in progress.
var ErrFetchRunning = errors.New("bir çekme işlemi zaten sürüyor")

// FetchAll starts fetching every company in the background.
func (s *SourceService) FetchAll() error {
	return s.start(func(ctx context.Context) error {
		_, err := s.collector.FetchAll(ctx)
		return err
	})
}

// FetchCompany starts fetching one company in the background.
func (s *SourceService) FetchCompany(slug string) error {
	if _, err := s.store.Company(context.Background(), slug); err != nil {
		return err
	}
	return s.start(func(ctx context.Context) error {
		_, err := s.collector.FetchCompanies(ctx, slug)
		return err
	})
}

func (s *SourceService) start(run func(context.Context) error) error {
	if s.collector.Progress().Running {
		return ErrFetchRunning
	}
	ctx := s.lifetime()
	go func() {
		if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			if errors.Is(err, collect.ErrBusy) {
				return
			}
			slog.Error("fetch failed", "err", err)
		}
	}()
	return nil
}
