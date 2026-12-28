package services

import (
	"context"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// EventPipelineProgress carries model.PipelineProgress while the queue works.
const EventPipelineProgress = "pipeline:progress"

// PipelineService serves extraction, the queue status and "URL ile ekle".
type PipelineService struct {
	pipe    *pipeline.Pipeline
	fetcher *webfetch.Fetcher
}

// NewPipelineService binds the service.
func NewPipelineService(p *pipeline.Pipeline, f *webfetch.Fetcher) *PipelineService {
	return &PipelineService{pipe: p, fetcher: f}
}

// ServiceStartup starts the queue workers on the app lifetime context and
// resumes work that a previous run left unfinished.
func (s *PipelineService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	return s.pipe.Start(ctx)
}

// ExtractJobs queues extraction for the given jobs. force re-runs jobs that
// are already done (served from the LLM cache when nothing changed). One
// request is capped at contract.MaxJobBatch so a click on a huge list cannot
// queue an unbounded amount of paid work by accident.
func (s *PipelineService) ExtractJobs(ctx context.Context, ids []int64, force bool) (int, error) {
	if len(ids) > contract.MaxJobBatch {
		return 0, i18n.NewError("svc.atMost2000JobsCan")
	}
	return s.pipe.EnqueueExtraction(ctx, ids, force, store.PriorityUserBatch)
}

// ExtractFiltered queues extraction for every job matching the inbox filter.
func (s *PipelineService) ExtractFiltered(ctx context.Context, filter model.JobFilter, force bool) (int, error) {
	return s.pipe.EnqueueFiltered(ctx, expandLegacyRoles(filter), force, contract.MaxJobBatch)
}

// CountExtractable says how many jobs of the filter an "Ayrıştır" would queue
// (for the confirmation text), capped at contract.MaxJobBatch.
func (s *PipelineService) CountExtractable(ctx context.Context, filter model.JobFilter, force bool) (int, error) {
	ids, err := s.pipe.Store.ExtractionTargets(ctx, expandLegacyRoles(filter), force, contract.MaxJobBatch)
	return len(ids), err
}

// Cancel stops the extraction that waits or runs, except the autopilot's.
func (s *PipelineService) Cancel(ctx context.Context) error {
	return s.pipe.Cancel(ctx)
}

// Progress returns the queue state (also pushed as EventPipelineProgress).
func (s *PipelineService) Progress(ctx context.Context) model.PipelineProgress {
	return s.pipe.Progress(ctx)
}

// AutoExtract reports the "yeni ilanları otomatik ayrıştır" toggle.
func (s *PipelineService) AutoExtract(ctx context.Context) bool {
	return s.pipe.AutoExtractEnabled(ctx)
}

// SetAutoExtract changes the toggle.
func (s *PipelineService) SetAutoExtract(ctx context.Context, on bool) error {
	return s.pipe.SetAutoExtract(ctx, on)
}

// AddByURL fetches a job page the user pasted and adds it as source "manual".
func (s *PipelineService) AddByURL(ctx context.Context, url string) (pipeline.AddResult, error) {
	res, err := s.pipe.AddByURL(ctx, s.fetcher, url)
	if err == nil {
		rescanAdded(ctx, s.pipe.Store, res.Created)
	}
	return res, err
}

// ExtractNewSince queues extraction for open, never-extracted jobs first seen
// since the given time, or left unread by earlier runs (see AutoSince); it backs the auto-extract toggle after a collection
// run. A no-op when the toggle is off or no provider is configured.
func (s *PipelineService) ExtractNewSince(ctx context.Context, since string) {
	if !s.pipe.AutoExtractEnabled(ctx) {
		return
	}
	ids, err := s.pipe.Store.ExtractionTargetsSince(ctx, s.pipe.AutoSince(ctx, since), 200)
	if err == nil && len(ids) > 0 {
		_, err = s.pipe.EnqueueExtraction(ctx, ids, false, store.PriorityBackground)
	}
	if err != nil {
		slog.Info("new jobs not queued for extraction", "err", err) // also: no provider chosen
	}
}
