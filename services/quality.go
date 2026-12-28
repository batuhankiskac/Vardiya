package services

import (
	"context"
	"log/slog"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/qualityscan"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// QualityService serves job quality flags: rescans, duplicate lists and
// merging. The flags themselves arrive with the job list and detail.
type QualityService struct {
	store *store.Store
}

// NewQualityService binds the service.
func NewQualityService(st *store.Store) *QualityService { return &QualityService{store: st} }

// rescanAdded checks a posting that was just added by hand: the user decides about
// it now, not after the next refresh. The job is stored; a failure waits for that.
func rescanAdded(ctx context.Context, st *store.Store, added bool) {
	if !added {
		return
	}
	if _, err := qualityscan.Run(ctx, st, time.Now()); err != nil {
		slog.Warn("quality scan after an added job", "err", err)
	}
}

// Rescan recomputes all flags and returns the counts per flag code.
func (s *QualityService) Rescan(ctx context.Context) (qualityscan.Result, error) {
	return qualityscan.Run(ctx, s.store, time.Now())
}

// Duplicates lists the other jobs of a job's duplicate group and the jobs
// already merged into it.
func (s *QualityService) Duplicates(ctx context.Context, jobID int64) (store.DuplicateInfo, error) {
	return s.store.Duplicates(ctx, jobID)
}

// Merge hides dupID and shows its links on keepID.
func (s *QualityService) Merge(ctx context.Context, dupID, keepID int64) error {
	if err := s.store.MergeJobs(ctx, dupID, keepID, model.FormatTime(time.Now())); err != nil {
		return err
	}
	_, err := qualityscan.Run(ctx, s.store, time.Now())
	return err
}

// Unmerge shows a merged job again.
func (s *QualityService) Unmerge(ctx context.Context, jobID int64) error {
	if err := s.store.UnmergeJob(ctx, jobID); err != nil {
		return err
	}
	_, err := qualityscan.Run(ctx, s.store, time.Now())
	return err
}
