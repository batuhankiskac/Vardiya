package autopilot

import (
	"context"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Usage is one budget line: calls used today against the cap.
type Usage struct {
	Used int `json:"used"`
	Cap  int `json:"cap"`
	Left int `json:"left"`
}

// Funnel counts jobs per stage. Unfinished stages count everything; the
// finished ones only what happened today (local day).
type Funnel struct {
	Candidate  int `json:"candidate"`
	Extracting int `json:"extracting"`
	Ready      int `json:"ready"`
	RankedDay  int `json:"rankedToday"`
	SkippedDay int `json:"skippedToday"`
}

// RunRecord is one logged run.
type RunRecord struct {
	ID           int64  `json:"id"`
	StartedAt    string `json:"startedAt"`
	FinishedAt   string `json:"finishedAt"`
	Trigger      string `json:"trigger"`
	NewJobs      int    `json:"newJobs"`
	Plausible    int    `json:"plausible"`
	Skipped      int    `json:"skipped"`
	ExtractCalls int    `json:"extractCalls"`
	RerankCalls  int    `json:"rerankCalls"`
	Notified     int    `json:"notified"`
	Summary      string `json:"summary"`
	Error        string `json:"error"`
}

// Status is the autopilot card on "Bugün" and in Settings.
type Status struct {
	Enabled   bool       `json:"enabled"`
	Running   bool       `json:"running"`
	Day       string     `json:"day"`
	Extract   Usage      `json:"extract"`
	Rerank    Usage      `json:"rerank"`
	Threshold int        `json:"threshold"`
	Funnel    Funnel     `json:"funnel"`
	LastRun   *RunRecord `json:"lastRun"`
	// Waiting explains why queued work is not moving ("" = nothing waits).
	Waiting string `json:"waiting"`
	// NoProvider: jobs can only get an approximate fit.
	NoProvider bool `json:"-"`
}

func usage(used, limit int) Usage { return Usage{Used: used, Cap: limit, Left: max(0, limit-used)} }

// Status assembles the current state.
func (r *Runner) Status(ctx context.Context) Status {
	cfg := LoadSettings(ctx, r.Store)
	now := r.Now()
	b := r.budget()
	ue, _ := b.Used(ctx, ClassExtract, now)
	ur, _ := b.Used(ctx, ClassRerank, now)
	st := Status{Enabled: cfg.Enabled, Running: r.Running(), Day: DayKey(now),
		Extract: usage(ue, cfg.MaxExtractPerDay), Rerank: usage(ur, cfg.MaxRerankPerDay),
		Threshold: match.LoadSettings(ctx, r.Store).Threshold}
	if m, ok := r.Match.(interface{ HasProvider(context.Context) bool }); ok {
		st.NoProvider = !m.HasProvider(ctx)
	}
	dayStart := dayStartUTC(now)
	_ = r.Store.DB().QueryRowContext(ctx, `SELECT
		COALESCE(SUM(stage = 'candidate'), 0), COALESCE(SUM(stage = 'extracting'), 0), COALESCE(SUM(stage = 'ready'), 0),
		COALESCE(SUM(stage = 'ranked' AND updated_at >= ?), 0), COALESCE(SUM(stage = 'skipped' AND updated_at >= ?), 0)
		FROM autopilot_jobs`, dayStart, dayStart).Scan(&st.Funnel.Candidate, &st.Funnel.Extracting, &st.Funnel.Ready, &st.Funnel.RankedDay, &st.Funnel.SkippedDay)
	var readable int // titles of alert mails wait for their text, not for the provider or a limit
	_ = r.Store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM autopilot_jobs a JOIN jobs j ON j.id = a.job_id WHERE a.stage = 'candidate' AND `+hasText).Scan(&readable)
	st.LastRun = r.lastRun(ctx)
	_, reading := r.providerPause(ClassExtract)
	_, scoring := r.providerPause(ClassRerank)
	r.mu.Lock()
	held := r.heldBack && scoring > 0
	r.mu.Unlock()
	if held {
		scoring = 0
	}
	failures := max(reading, scoring)
	var noReader error
	if x, ok := r.Extract.(interface{ CanExtract(context.Context) error }); ok && readable > 0 {
		noReader = x.CanExtract(ctx)
	}
	prof, err := r.Profile()
	switch {
	case !cfg.Enabled:
	case err == nil && prof.Empty():
		st.Waiting = i18n.L("autopilot.note.fillProfile")
	case noReader != nil:
		st.Waiting = i18n.L("autopilot.waiting.noReader", noReader.Error())
	case st.Funnel.Ready > 0 && st.NoProvider:
		st.Waiting = i18n.L("autopilot.waiting.noScorer")
	case readable+st.Funnel.Ready > 0 && failures > 0:
		st.Waiting = i18n.L("autopilot.waiting.provider")
	case st.Funnel.Ready > 0 && held:
		st.Waiting = i18n.L("autopilot.waiting.posting")
	case readable > 0 && st.Extract.Left == 0:
		st.Waiting = i18n.L("autopilot.waiting.extractLimit")
	case st.Funnel.Ready > 0 && st.Rerank.Left == 0:
		st.Waiting = i18n.L("autopilot.waiting.rerankLimit")
	}
	return st
}

// dayStartUTC is the start of the current local day as a TimeFormat string.
func dayStartUTC(t time.Time) string {
	y, m, d := t.In(Zone).Date()
	return model.FormatTime(time.Date(y, m, d, 0, 0, 0, 0, Zone))
}

func (r *Runner) lastRun(ctx context.Context) *RunRecord {
	var rr RunRecord
	err := r.Store.DB().QueryRowContext(ctx, `SELECT id, started_at, finished_at, trigger, new_jobs, plausible, skipped,
		extract_calls, rerank_calls, notified, summary, error FROM autopilot_runs ORDER BY id DESC LIMIT 1`).Scan(
		&rr.ID, &rr.StartedAt, &rr.FinishedAt, &rr.Trigger, &rr.NewJobs, &rr.Plausible, &rr.Skipped,
		&rr.ExtractCalls, &rr.RerankCalls, &rr.Notified, &rr.Summary, &rr.Error)
	if err != nil {
		return nil
	}
	return &rr
}
