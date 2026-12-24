package services

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// EventPipelineProgress carries model.PipelineProgress while the queue works.
const EventPipelineProgress = "pipeline:progress"

// maxBatch bounds one "Ayrıştır" request so a click on a huge list cannot
// queue an unbounded amount of paid work by accident.
const maxBatch = 2000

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
// are already done (served from the LLM cache when nothing changed).
func (s *PipelineService) ExtractJobs(ctx context.Context, ids []int64, force bool) (int, error) {
	if len(ids) > maxBatch {
		return 0, i18n.NewError("svc.atMost2000JobsCan")
	}
	return s.pipe.EnqueueExtraction(ctx, ids, force, 5)
}

// ExtractFiltered queues extraction for every job matching the inbox filter.
func (s *PipelineService) ExtractFiltered(ctx context.Context, filter model.JobFilter, force bool) (int, error) {
	return s.pipe.EnqueueFiltered(ctx, expandLegacyRoles(filter), force, maxBatch)
}

// CountExtractable says how many jobs of the filter an "Ayrıştır" would queue
// (for the confirmation text), capped at maxBatch.
func (s *PipelineService) CountExtractable(ctx context.Context, filter model.JobFilter, force bool) (int, error) {
	ids, err := s.pipe.Store.ExtractionTargets(ctx, expandLegacyRoles(filter), force, maxBatch)
	return len(ids), err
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
	return s.pipe.AddByURL(ctx, s.fetcher, url)
}

// ExtractNewSince queues extraction for open, never-extracted jobs first seen
// since the given time; it backs the auto-extract toggle after a collection
// run. A no-op when the toggle is off or no provider is configured.
func (s *PipelineService) ExtractNewSince(ctx context.Context, since string) {
	if !s.pipe.AutoExtractEnabled(ctx) {
		return
	}
	ids, err := s.pipe.Store.ExtractionTargetsSince(ctx, since, 200)
	if err != nil || len(ids) == 0 {
		return
	}
	_, _ = s.pipe.EnqueueExtraction(ctx, ids, false, 0)
}
