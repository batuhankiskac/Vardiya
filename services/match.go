package services

import (
	"context"
	"log/slog"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// EventMatchProgress carries model.MatchProgress while a matching run works.
const EventMatchProgress = "match:progress"

// MatchService serves matching: starting runs, progress, settings, status.
type MatchService struct {
	engine *match.Engine
	store  *store.Store
	file   profile.File
}

// NewMatchService binds the service.
func NewMatchService(e *match.Engine, st *store.Store, f profile.File) *MatchService {
	return &MatchService{engine: e, store: st, file: f}
}

// ServiceStartup resumes rerank items a previous session left in the queue
// (the app was quit mid-run). It runs on the app lifetime context.
func (s *MatchService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if n, err := s.engine.Resume(ctx); err != nil {
		slog.Warn("resume matching", "err", err)
	} else if n > 0 {
		slog.Info("matching resumed", "items", n)
	}
	return nil
}

// MatchStatus is what the inbox needs to decide what to offer.
type MatchStatus struct {
	HasProfile bool `json:"hasProfile"`
	// ProfileUnreadable: profile.yaml is damaged, which is not the same as empty.
	ProfileUnreadable bool `json:"profileUnreadable"`
	// HasProvider: a provider is chosen for scoring. Without one a run ends
	// with the approximate fit, costs nothing and needs no confirmation.
	HasProvider bool           `json:"hasProvider"`
	Matched     int            `json:"matched"`
	Stale       int            `json:"stale"` // results computed against an older profile
	Settings    match.Settings `json:"settings"`
	Running     bool           `json:"running"`
}

// Status reports the profile and result counts.
func (s *MatchService) Status(ctx context.Context) (MatchStatus, error) {
	st := MatchStatus{Settings: match.LoadSettings(ctx, s.store), Running: s.engine.Progress().Active}
	if p, err := s.file.Load(); err == nil {
		st.HasProfile = !p.Empty()
		if err := match.Recheck(ctx, s.store, p, time.Now()); err != nil { // after a refresh or a reading by the AI
			slog.Warn("recheck excluded jobs", "err", err)
		}
	} else {
		st.ProfileUnreadable = true
	}
	st.HasProvider = s.engine.HasProvider(ctx)
	var err error
	st.Matched, st.Stale, err = s.store.MatchCounts(ctx, st.HasProvider)
	return st, err
}

// Start matches the given jobs in the background. selected marks an
// explicit user choice (rerank all of them, even ones a hard filter excludes).
func (s *MatchService) Start(_ context.Context, ids []int64, selected, force bool) error {
	if len(ids) == 0 {
		return i18n.NewError("match.err.noJobs")
	}
	if len(ids) > contract.MaxJobBatch {
		return i18n.NewError("match.err.tooManyJobs")
	}
	// The run outlives the request that started it.
	return s.engine.Start(context.Background(), match.RunRequest{IDs: ids, Selected: selected, Force: force})
}

// StartFiltered matches every job of the inbox filter (max contract.MaxJobBatch,
// those never looked at first)
// and returns how many jobs it will look at.
func (s *MatchService) StartFiltered(ctx context.Context, filter model.JobFilter, force bool) (int, error) {
	filter = expandLegacyRoles(filter)
	ids, err := s.store.MatchTargets(ctx, filter, contract.MaxJobBatch)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, i18n.NewError("svc.emptyList")
	}
	return len(ids), s.Start(ctx, ids, false, force)
}

// StartStale matches again every result the status counts as stale (max
// contract.MaxJobBatch), whatever the inbox filter shows, and returns how many
// jobs it will look at.
func (s *MatchService) StartStale(ctx context.Context) (int, error) {
	ids, err := s.store.StaleMatchIDs(ctx, s.engine.HasProvider(ctx), contract.MaxJobBatch)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, i18n.NewError("match.err.noJobs")
	}
	return len(ids), s.Start(ctx, ids, false, false)
}

// CountFiltered says how many jobs "Eşleştir" would look at for the filter.
func (s *MatchService) CountFiltered(ctx context.Context, filter model.JobFilter) (int, error) {
	filter = expandLegacyRoles(filter)
	ids, err := s.store.JobIDs(ctx, filter, contract.MaxJobBatch)
	return len(ids), err
}

// Cancel stops the active run.
func (s *MatchService) Cancel() { s.engine.Cancel() }

// Progress returns the latest progress snapshot.
func (s *MatchService) Progress() model.MatchProgress { return s.engine.Progress() }

// GetSettings returns the matching settings.
func (s *MatchService) GetSettings(ctx context.Context) match.Settings {
	return match.LoadSettings(ctx, s.store)
}

// SaveSettings stores the matching settings.
func (s *MatchService) SaveSettings(ctx context.Context, v match.Settings) error {
	if v.Embedding.Mode == "provider" && v.Embedding.ProviderID != "" {
		// The form may still hold a provider that was deleted meanwhile.
		if _, err := s.store.Provider(ctx, v.Embedding.ProviderID); err != nil {
			return i18n.NewError("match.err.embedConfig")
		}
	}
	return match.SaveSettings(ctx, s.store, v)
}

// RescoreRanked recomputes and stores the scores of all ranked jobs with the
// current scoring config, leaving their rubric rows intact.
func (s *MatchService) RescoreRanked(ctx context.Context) (match.RescoreResult, error) {
	if s.engine != nil && s.engine.Active() {
		return match.RescoreResult{}, match.ErrBusy
	}
	cfg := match.LoadSettings(ctx, s.store).Scoring
	return match.RescoreRanked(ctx, s.store, cfg)
}

// StartUnscored matches the open, untriaged jobs that were never scored and
// pass the hard filters (the "Bugün" next-step button). It goes through the
// same engine run as "Eşleştir": local prefilter, then the best topN go to the
// provider. Returns how many jobs it will look at.
func (s *MatchService) StartUnscored(ctx context.Context) (int, error) {
	return s.StartUnscoredTop(ctx, 0)
}

// maxUnscoredTop bounds the topN override (same ceiling as Settings.TopN).
const maxUnscoredTop = 500

// StartUnscoredTop is StartUnscored with a per-run cap on the provider
// reranks: topN > 0 overrides Settings.TopN for this run only (the
// onboarding scores the best 10 so the first results arrive in a minute and
// cost little); topN <= 0 keeps the configured TopN.
func (s *MatchService) StartUnscoredTop(ctx context.Context, topN int) (int, error) {
	prof, err := s.file.Load()
	if err != nil || prof.Empty() {
		return 0, i18n.NewError("match.err.noProfileFirst")
	}
	_, ids, err := match.UnscoredEligible(ctx, s.store, prof, time.Now())
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, ErrNoUnscored
	}
	if len(ids) > contract.MaxJobBatch {
		ids = ids[:contract.MaxJobBatch]
	}
	if topN > maxUnscoredTop {
		topN = maxUnscoredTop
	}
	if topN < 0 {
		topN = 0
	}
	// The run outlives the request that started it.
	return len(ids), s.engine.Start(context.Background(), match.RunRequest{IDs: ids, Limit: topN})
}

// ErrNoUnscored means every eligible job is already scored (or none passes
// the hard filters).
var ErrNoUnscored = i18n.NewError("match.err.noUnscored")
