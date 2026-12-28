package match

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Runner is the part of llm.Manager the reranker needs (tests fake it).
type Runner interface {
	Run(ctx context.Context, t llm.Task, req llm.Request) (llm.Response, error)
}

// Settings are the user-tunable matching knobs, stored in the settings table.
type Settings struct {
	TopN        int             `json:"topN"`        // jobs reranked per run (default 40)
	Threshold   int             `json:"threshold"`   // "Sadece bana uygun" minimum score (default 60)
	RerankClass string          `json:"rerankClass"` // "bulk" (default) or "quality"
	Embedding   EmbeddingConfig `json:"embedding"`
	Scoring     ScoringConfig   `json:"scoring"` // rubric score weights and cap
}

// SettingKey is the settings-table key of Settings.
const SettingKey = "match.settings"

// DefaultSettings are used until the user changes something.
func DefaultSettings() Settings {
	return Settings{TopN: 40, Threshold: 60, RerankClass: llm.ClassBulk, Embedding: EmbeddingConfig{Mode: "auto"}, Scoring: DefaultScoringConfig()}
}

// LoadSettings reads the stored settings, filling gaps with defaults.
func LoadSettings(ctx context.Context, st *store.Store) Settings {
	s := DefaultSettings()
	if v, err := st.GetSetting(ctx, SettingKey); err == nil && v != "" {
		_ = json.Unmarshal([]byte(v), &s)
	}
	if s.TopN < 1 || s.TopN > 500 {
		s.TopN = 40
	}
	if s.Threshold < 0 || s.Threshold > 100 {
		s.Threshold = 60
	}
	if !llm.ValidClass(s.RerankClass) {
		s.RerankClass = llm.ClassBulk
	}
	if s.Embedding.Mode == "" {
		s.Embedding.Mode = "auto"
	}
	s.Scoring = scoringWithDefaults(s.Scoring)
	return s
}

// SaveSettings validates and stores the settings.
func SaveSettings(ctx context.Context, st *store.Store, s Settings) error {
	if s.TopN < 1 || s.TopN > 500 {
		return i18n.NewError("match.err.topN")
	}
	if s.Threshold < 0 || s.Threshold > 100 {
		return i18n.NewError("match.err.threshold")
	}
	if !llm.ValidClass(s.RerankClass) {
		return i18n.NewError("match.err.rerankClass")
	}
	switch s.Embedding.Mode {
	case "auto", "off":
	case "provider":
		if s.Embedding.ProviderID == "" || s.Embedding.Model == "" {
			return i18n.NewError("match.err.embedConfig")
		}
	default:
		return i18n.NewError("match.err.embedMode")
	}
	// Callers that predate configurable scoring pass a zero Scoring block; an
	// explicit zero field inside a non-zero block is still rejected below.
	if s.Scoring == (ScoringConfig{}) {
		s.Scoring = DefaultScoringConfig()
	}
	if err := s.Scoring.Validate(); err != nil {
		return err
	}
	b, _ := json.Marshal(s)
	return st.SetSetting(ctx, SettingKey, string(b))
}

// RescoreResult reports what a post-hoc rescore pass touched.
type RescoreResult struct {
	Updated int `json:"updated"` // ranked rows whose score was recomputed and stored
	Skipped int `json:"skipped"` // ranked rows without parseable rubric rows
	Failed  int `json:"failed"`  // rows whose update failed
}

// RescoreRanked recomputes the score of every ranked job from its stored
// rubric rows and cfg, updating jobs.match_score and the capped flag inside
// jobs.match_reasons while leaving the rubric rows untouched. Ranked rows
// without parseable rubric JSON are skipped.
func RescoreRanked(ctx context.Context, st *store.Store, cfg ScoringConfig) (RescoreResult, error) {
	rows, err := st.RankedMatches(ctx)
	if err != nil {
		return RescoreResult{}, err
	}
	var res RescoreResult
	for _, row := range rows {
		var raw map[string]json.RawMessage
		if row.Reasons == "" || json.Unmarshal([]byte(row.Reasons), &raw) != nil {
			res.Skipped++
			continue
		}
		rb, ok := raw["rubric"]
		if !ok {
			res.Skipped++
			continue
		}
		var rubric []model.RubricRow
		if json.Unmarshal(rb, &rubric) != nil || len(rubric) == 0 {
			res.Skipped++
			continue
		}
		score, capped := ScoreWith(rubric, cfg)
		cb, err := json.Marshal(capped)
		if err != nil {
			res.Failed++
			continue
		}
		raw["capped"] = cb
		reasons, err := json.Marshal(raw)
		if err != nil {
			res.Failed++
			continue
		}
		if err := st.UpdateMatchScore(ctx, row.ID, float64(score), string(reasons)); err != nil {
			res.Failed++
			continue
		}
		res.Updated++
	}
	return res, nil
}

// Engine runs matching. One run at a time.
type Engine struct {
	Store *store.Store
	LLM   Runner
	// Profile loads the current master profile.
	Profile func() (*profile.Profile, error)
	// Embedder resolves the embedding source for a run (nil = keyword only).
	Embedder func(ctx context.Context, cfg EmbeddingConfig) (Embedder, error)
	Emit     func(model.MatchProgress)
	Now      func() time.Time
	// Workers is the number of concurrent rerank calls (default 3); the
	// per-provider limit in llm.Manager applies on top.
	Workers int

	mu            sync.Mutex
	running       bool
	cancel        context.CancelFunc
	userCancelled bool // Cancel() was called for the current run (vs. app shutdown)
	prog          model.MatchProgress
}

// NewEngine builds an engine with no-op defaults for Emit and Now.
func NewEngine(st *store.Store, r Runner, prof func() (*profile.Profile, error)) *Engine {
	return &Engine{Store: st, LLM: r, Profile: prof, Emit: func(model.MatchProgress) {}, Now: time.Now, Workers: 3}
}

// RunRequest selects what to match.
type RunRequest struct {
	IDs []int64
	// Selected marks the jobs as explicitly chosen by the user: every one is
	// reranked by the LLM (no top-N cut) even when a hard filter excludes it.
	Selected bool
	// Force recomputes results that are still fresh.
	Force bool
	// Limit caps the LLM reranks of this run (0 = Settings.TopN). The
	// autopilot sets it so its daily budget is never exceeded.
	Limit int
}

// Result summarises a run.
type Result struct {
	Total       int    `json:"total"`
	FilteredOut int    `json:"filteredOut"`
	Prefiltered int    `json:"prefiltered"`
	Ranked      int    `json:"ranked"`
	Failed      int    `json:"failed"`
	Skipped     int    `json:"skipped"` // fresh results left alone
	Method      string `json:"method"`
	Warning     string `json:"warning"`
	// Local: no provider is chosen, so the run ended with the approximate fit.
	Local bool `json:"local"`
	// Aborted: a provider error stopped the rerank, so jobs without a score were
	// not judged.
	Aborted bool `json:"-"`
	// Unjudged counts the failed jobs that the provider, not the posting, is to
	// blame for (part of Failed).
	Unjudged int `json:"-"`
}

// Progress returns the latest progress snapshot.
func (e *Engine) Progress() model.MatchProgress {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.prog
}

func (e *Engine) publish(f func(p *model.MatchProgress)) {
	e.mu.Lock()
	f(&e.prog)
	p := e.prog
	e.mu.Unlock()
	if e.Emit != nil {
		e.Emit(p)
	}
}

// begin claims the engine for one run and resets the progress to prog; ok is
// false while another run is active. The caller must call end with the run's
// outcome, which publishes the final progress and frees the engine.
func (e *Engine) begin(ctx context.Context, prog model.MatchProgress) (rctx context.Context, end func(Result, error), ok bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running {
		return nil, nil, false
	}
	e.running = true
	e.userCancelled = false
	rctx, cancel := context.WithCancel(ctx)
	e.cancel = cancel
	prog.Active = true
	e.prog = prog
	return rctx, func(res Result, err error) {
		e.publish(func(p *model.MatchProgress) {
			p.Active, p.Phase, p.Current = false, "done", ""
			switch {
			case errors.Is(err, context.Canceled):
				p.Summary = i18n.L("match.progress.stopped")
			case err != nil:
				p.LastError, p.Summary = err.Error(), i18n.L("match.progress.failed", err.Error())
			default:
				p.Summary = res.Summary()
				if res.Warning != "" {
					p.LastError = res.Warning
				}
			}
		})
		cancel()
		e.mu.Lock()
		e.running = false
		e.mu.Unlock()
	}, true
}

// Start runs matching in the background. It fails when a run is active.
func (e *Engine) Start(ctx context.Context, req RunRequest) error {
	rctx, end, ok := e.begin(ctx, model.MatchProgress{Phase: "filter", Total: len(req.IDs)})
	if !ok {
		return ErrBusy
	}
	go func() { end(e.Execute(rctx, req)) }()
	return nil
}

// RunExclusive runs matching synchronously, but only when no other run is
// active (Start or another RunExclusive); it fails otherwise. Background
// callers such as the autopilot use it so they never overlap a user's run.
func (e *Engine) RunExclusive(ctx context.Context, req RunRequest) (Result, error) {
	rctx, end, ok := e.begin(ctx, model.MatchProgress{Phase: "filter", Total: len(req.IDs)})
	if !ok {
		return Result{}, ErrBusy
	}
	res, err := e.Execute(rctx, req)
	end(res, err)
	return res, err
}

// Active reports whether a run is in progress.
func (e *Engine) Active() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

// ErrBusy is returned by RunExclusive while another run is active.
var ErrBusy = i18n.NewError("match.err.busy")

// Cancel stops an active run.
func (e *Engine) Cancel() {
	e.mu.Lock()
	c := e.cancel
	e.userCancelled = true
	e.mu.Unlock()
	if c != nil {
		c()
	}
}

// Summary is the one-line outcome in the UI language of the run.
func (r Result) Summary() string {
	parts := []string{i18n.LN("match.summary.total", r.Total, r.Total)}
	if r.Ranked > 0 {
		parts = append(parts, i18n.L("match.summary.ranked", r.Ranked))
	}
	if r.Prefiltered > 0 {
		parts = append(parts, i18n.L("match.summary.prefiltered", r.Prefiltered))
	}
	if r.FilteredOut > 0 {
		parts = append(parts, i18n.L("match.summary.filtered", r.FilteredOut))
	}
	if r.Skipped > 0 {
		parts = append(parts, i18n.L("match.summary.skipped", r.Skipped))
	}
	if r.Failed > 0 {
		parts = append(parts, i18n.LN("match.summary.failed", r.Failed, r.Failed))
	}
	if r.Local {
		return strings.Join(parts, " · ") + ". " + i18n.L("match.summary.local")
	}
	return strings.Join(parts, " · ")
}

func hashOf(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// jobSearchText is the text compared with the profile by the prefilters.
func jobSearchText(j model.Job) string {
	return strings.Join([]string{j.Title, j.Summary, strings.Join(j.SkillsRequired, " "), strings.Join(j.SkillsNice, " "), contract.Clip(j.DescriptionText, 1500)}, ". ")
}

func jobTokens(j model.Job) []string {
	var t []string
	for range 3 {
		t = append(t, Tokens(j.Title)...)
	}
	for range 2 {
		t = append(t, Tokens(strings.Join(j.SkillsRequired, " "))...)
	}
	t = append(t, Tokens(strings.Join(j.SkillsNice, " "))...)
	t = append(t, Tokens(j.Summary)...)
	t = append(t, Tokens(contract.Clip(j.DescriptionText, 4000))...)
	return t
}

// editedByUser reports a job with a field the user corrected.
func editedByUser(j model.Job) bool {
	for _, src := range j.FieldSrc {
		if src == store.SrcUser {
			return true
		}
	}
	return false
}

type cand struct {
	row    store.MatchRow
	filter model.HardFilterResult
	pre    float64
	hash   string
	method string
}

// prefiltered is the stored result of a job that no provider scored.
func prefiltered(fit *localFitter, j model.Job, filter model.HardFilterResult, method string, pre float64, pv, at string) store.MatchRecord {
	local, skills := fit.fit(j)
	return store.MatchRecord{Status: model.MatchPrefiltered, Pre: pre, Profile: pv, At: at,
		Reasons: model.MatchReasons{Filter: filter, Method: method, Prefilter: pre, Local: local, LocalSkills: skills}}
}

// Execute runs matching synchronously (tests call it directly).
func (e *Engine) Execute(ctx context.Context, req RunRequest) (Result, error) {
	var res Result
	prof, err := e.Profile()
	if err != nil {
		return res, err
	}
	if prof.Empty() {
		return res, i18n.NewError("match.err.noProfile")
	}
	cfg := LoadSettings(ctx, e.Store)
	pv := profile.MatchVersion(prof)
	_ = e.Store.SetSetting(ctx, model.SettingProfileVersion, pv)
	// The user may have switched the profile since it was read.
	if cur, err := e.Profile(); err == nil && profile.MatchVersion(cur) != pv {
		_ = e.Store.SetSetting(ctx, model.SettingProfileVersion, profile.MatchVersion(cur))
	}
	now := e.Now()
	at := model.FormatTime(now)

	rows, err := e.Store.MatchRows(ctx, req.IDs)
	if err != nil {
		return res, err
	}
	res.Total = len(rows)
	e.publish(func(p *model.MatchProgress) { p.Total, p.Phase = len(rows), "filter" })

	// Stage 1: hard filters (code).
	var cands []*cand
	for _, r := range rows {
		hash := hashOf(pv, hashOf(jobPromptText(r.Job)), PromptVersion)
		if !req.Force && r.Status == model.MatchRanked && r.Hash == hash && r.Profile == pv &&
			(req.Selected || r.Forced || !(editedByUser(r.Job) || r.Reread || r.OwnDeadline) || HardFilters(prof, r.Job, now).Passed) { // the hash does not cover every field the filters read
			res.Skipped++
			continue
		}
		f := HardFilters(prof, r.Job, now)
		if !f.Passed && !req.Selected {
			rec := store.MatchRecord{Status: model.MatchFilteredOut, Reasons: model.MatchReasons{Filter: f}, Profile: pv, At: at}
			if err := e.Store.SaveMatch(ctx, r.Job.ID, rec); err != nil {
				return res, err
			}
			res.FilteredOut++
			continue
		}
		cands = append(cands, &cand{row: r, filter: f, hash: hash})
	}
	e.publish(func(p *model.MatchProgress) { p.Done = res.FilteredOut + res.Skipped })

	// Stage 2: cheap local prefilter.
	e.publish(func(p *model.MatchProgress) { p.Phase = "prefilter" })
	res.Method = e.prefilter(ctx, prof, cands, cfg, at, &res)
	if err := ctx.Err(); err != nil {
		return res, err // stopped before anything was sent
	}
	for _, c := range cands {
		c.method = res.Method
	}

	// Choose who goes to the LLM.
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].pre > cands[j].pre })
	top := cands
	if !req.Selected { // a posting without a text cannot be scored and takes no place
		top = nil
		for _, c := range cands {
			if contract.HasPostingText(c.row.Job.DescriptionText) {
				top = append(top, c)
			}
		}
	}
	topN := cfg.TopN
	if req.Limit > 0 {
		topN = req.Limit
	}
	if !req.Selected && len(top) > topN {
		top = top[:topN]
	}
	if req.Selected && len(top) > 60 {
		top = top[:60]
	}
	fit := newLocalFitter(prof)
	inTop := map[int64]bool{}
	for _, c := range top {
		inTop[c.row.Job.ID] = true
	}
	for _, c := range cands {
		if inTop[c.row.Job.ID] {
			continue
		}
		if hasRank(c.row) { // an older score is kept, and stays marked as old
			res.Skipped++
			continue
		}
		if err := e.Store.SaveMatch(ctx, c.row.Job.ID, prefiltered(fit, c.row.Job, c.filter, res.Method, c.pre, pv, at)); err != nil {
			return res, err
		}
		res.Prefiltered++
	}
	e.publish(func(p *model.MatchProgress) {
		p.Done = res.FilteredOut + res.Skipped + res.Prefiltered
		p.ToRerank = len(top)
	})

	// Stage 3: LLM rubric rerank of the top candidates.
	if len(top) > 0 {
		e.rerank(ctx, prof, top, cfg, pv, at, req.Selected, &res)
	}
	return res, ctx.Err()
}

// prefilter scores candidates locally and returns the method used.
func (e *Engine) prefilter(ctx context.Context, prof *profile.Profile, cands []*cand, cfg Settings, at string, res *Result) string {
	if len(cands) == 0 {
		return "bm25"
	}
	if e.Embedder != nil && cfg.Embedding.Mode != "off" {
		if emb, err := e.Embedder(ctx, cfg.Embedding); err == nil {
			texts := make([]string, 0, len(cands)+1)
			texts = append(texts, contract.Clip(profile.SearchText(prof), 6000))
			for _, c := range cands {
				texts = append(texts, jobSearchText(c.row.Job))
			}
			vecs, err := EmbedCached(ctx, e.Store, emb, texts, at)
			if err == nil {
				for i, c := range cands {
					c.pre = max(0, Cosine(vecs[0], vecs[i+1]))
				}
				return "embedding"
			}
			slog.Warn("embedding prefilter failed, using keywords", "err", err)
			res.Warning = i18n.L("match.warn.embedFallback", err.Error())
		} else if cfg.Embedding.Mode == "provider" {
			res.Warning = i18n.L("match.warn.embedFallback", err.Error())
		}
	}
	docs := make([][]string, len(cands))
	for i, c := range cands {
		docs[i] = jobTokens(c.row.Job)
	}
	q := QueryTerms(profile.SkillTerms(prof), strings.Join(prof.Preferences.TargetRoles, " "), profile.SearchText(prof))
	// The field of work joins a Turkish profile and an English posting, which
	// have no word in common.
	fields := TargetFields(prof)
	for i, c := range cands {
		if fields[c.row.Job.RoleCategory] {
			docs[i] = append(docs[i], targetField)
		}
	}
	bm := NewBM25(docs)
	if len(fields) > 0 {
		q[targetField] = 4
	}
	up := bm.Upper(q)
	for i, c := range cands {
		if up > 0 {
			c.pre = bm.Score(q, i) / up
		}
	}
	return "bm25"
}

// rerank sends the top candidates to the LLM through the SQLite job queue
// (kind store.KindRerank): every candidate is enqueued first, then workers
// claim items until none are left. An app quit mid-run leaves the items
// pending/running in the database and Resume picks them up on the next start;
// the LLM cache (keyed by the full prompt) makes already-answered items free,
// so a resumed run never pays twice for the same job.
func (e *Engine) rerank(ctx context.Context, prof *profile.Profile, top []*cand, cfg Settings, pv, at string, selected bool, res *Result) {
	if !llm.HasRoute(ctx, e.LLM, cfg.RerankClass) {
		// Normal for a user without a provider, so no error. Aborted: the jobs
		// still wait for a score, which the autopilot has to know.
		res.Local, res.Aborted = true, true
		e.saveUnranked(ctx, newLocalFitter(prof), top, pv, at, res)
		return
	}
	// Only one run is active: an item still "running" is left from a run that could
	// not write its outcome, and would keep its job from being scored again.
	_, _ = e.Store.ResetRunningKind(ctx, store.KindRerank)
	if pend, run, _, _, err := e.Store.QueueCounts(ctx, store.KindRerank); err == nil && pend+run == 0 {
		// New batch: finished/failed rows of earlier batches are not shown again.
		_ = e.Store.PurgeFinished(ctx, store.KindRerank)
		_ = e.Store.PurgeFailed(ctx, store.KindRerank)
	}
	for _, c := range top {
		away, _ := e.Store.PutAway(ctx, c.row.Job.ID)
		pl, _ := json.Marshal(rerankPayload{Away: away, JobID: c.row.Job.ID, Hash: c.hash, Pre: c.pre, Method: res.Method,
			Filter: c.filter, Forced: selected, Profile: pv, At: at})
		key := store.QueueKey(store.KindRerank, c.row.Job.ID)
		// Enqueue keeps an item that waits already; one of an earlier run may
		// belong to an old profile and would be dropped without a score.
		_ = e.Store.DeletePending(ctx, store.KindRerank, key)
		if _, err := e.Store.Enqueue(ctx, store.KindRerank, key, string(pl), store.PriorityBackground); err != nil {
			slog.Warn("enqueue rerank", "job", c.row.Job.ID, "err", err)
			res.Failed++
		}
	}
	e.drain(ctx, prof, cfg, pv, res)
}

// rerankPayload is what a queued rerank item needs to finish after a
// restart: the local prefilter outcome and the run's settings. The job itself
// is re-read from the database.
type rerankPayload struct {
	JobID   int64                  `json:"jobId"`
	Hash    string                 `json:"hash"`
	Pre     float64                `json:"pre"`
	Method  string                 `json:"method"`
	Filter  model.HardFilterResult `json:"filter"`
	Forced  bool                   `json:"forced"`
	Away    bool                   `json:"away,omitempty"` // hidden or merged already when it was queued
	Profile string                 `json:"profile"`        // profile version the run started with
	At      string                 `json:"at"`
}

// revision is that of the provider settings, 0 for a runner without any (tests).
func (e *Engine) revision() int {
	if r, ok := e.LLM.(interface{ Revision() int }); ok {
		return r.Revision()
	}
	return 0
}

// drain works off every pending rerank item with Engine.Workers goroutines
// and returns when the queue has no runnable item left.
func (e *Engine) drain(ctx context.Context, prof *profile.Profile, cfg Settings, pv string, res *Result) {
	valid := profile.FactIDs(prof)
	fit := newLocalFitter(prof)
	profText := profile.PromptText(prof, e.Now())
	task := llm.Task{Class: cfg.RerankClass, Name: "match", PromptVersion: PromptVersion, Validate: validateRubric}
	workers := max(1, e.Workers)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var fatal error
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				stop := fatal != nil
				mu.Unlock()
				if stop || ctx.Err() != nil {
					return
				}
				it, ok, err := e.Store.ClaimNextKind(ctx, e.Now(), store.KindRerank)
				if err != nil || !ok {
					return
				}
				var pl rerankPayload
				if json.Unmarshal([]byte(it.Payload), &pl) != nil || pl.Profile != pv {
					// Unreadable, or queued against an older profile: the result
					// would be stale on arrival. A fresh run re-enqueues it.
					_ = e.Store.DeleteItem(context.WithoutCancel(ctx), it.ID)
					continue
				}
				rows, err := e.Store.MatchRows(ctx, []int64{pl.JobID})
				if err != nil || len(rows) == 0 {
					_ = e.Store.DeleteItem(context.WithoutCancel(ctx), it.ID)
					continue
				}
				c := &cand{row: rows[0], filter: pl.Filter, pre: pl.Pre, hash: pl.Hash, method: pl.Method}
				if away, err := e.Store.PutAway(ctx, pl.JobID); err == nil && away && !pl.Away {
					bg := context.WithoutCancel(ctx)
					if !hasRank(c.row) {
						_ = e.Store.SaveMatch(bg, c.row.Job.ID, prefiltered(fit, c.row.Job, c.filter, c.method, c.pre, pv, pl.At))
					}
					_ = e.Store.CompleteItem(bg, it.ID)
					e.publish(func(p *model.MatchProgress) { p.Reranked++; p.Done++ })
					continue
				}
				e.publish(func(p *model.MatchProgress) { p.Phase, p.Current = "rerank", c.row.Job.Title })
				rev := e.revision()
				rec, err := e.rerankOne(ctx, task, profText, valid, c, pv, pl.At, pl.Forced, cfg.Scoring)
				fault := llm.FaultOf(err)
				if err == nil {
					rec.Title = c.row.Job.Title // the board may have replaced the posting meanwhile
					err = e.Store.SaveMatch(ctx, c.row.Job.ID, rec)
					if errors.Is(err, store.ErrNotFound) {
						_ = e.Store.CompleteItem(context.WithoutCancel(ctx), it.ID)
						e.publish(func(p *model.MatchProgress) { p.Reranked++; p.Done++ })
						continue
					}
				}
				if ctx.Err() != nil && err != nil {
					return // interrupted: the item stays running and is resumed later
				}
				bg := context.WithoutCancel(ctx)
				mu.Lock()
				if err != nil {
					res.Failed++
					if fault != llm.FaultItem {
						res.Unjudged++
					}
					if fault == llm.FaultRejected && fatal == nil && e.revision() == rev {
						fatal = err
					}
				} else {
					res.Ranked++
				}
				mu.Unlock()
				if err != nil {
					_, _ = e.Store.FailItem(bg, it, err.Error(), time.Time{})
					// Keep the prefilter result for a failed rerank.
					if !hasRank(c.row) {
						_ = e.Store.SaveMatch(bg, c.row.Job.ID, prefiltered(fit, c.row.Job, c.filter, c.method, c.pre, pv, pl.At))
					}
				} else {
					_ = e.Store.CompleteItem(bg, it.ID)
				}
				e.publish(func(p *model.MatchProgress) {
					p.Reranked++
					p.Done++
					if err != nil {
						p.Failed++
						p.LastError = err.Error()
					}
				})
			}
		}()
	}
	wg.Wait()
	bg := context.WithoutCancel(ctx)
	switch {
	case fatal != nil:
		// A permanent error (no provider, bad key) fails every remaining item too.
		res.Warning = fatal.Error()
		res.Aborted = true
		e.keepPrefiltered(bg, fit, pv, res)
		_ = e.Store.DeleteUnfinished(bg, store.KindRerank)
	case ctx.Err() != nil:
		e.mu.Lock()
		user := e.userCancelled
		e.mu.Unlock()
		if user {
			_ = e.Store.DeleteUnfinished(bg, store.KindRerank)
		} else {
			// Shutdown: put in-flight items back so the next start resumes them.
			_, _ = e.Store.ResetRunningKind(bg, store.KindRerank)
		}
	}
	e.publish(func(p *model.MatchProgress) { p.Current = "" })
}

// hasRank reports whether the job already has an LLM score, also one made with
// an older profile (it stays marked as such). A failed re-score must not
// replace it with the weaker prefilter result.
func hasRank(r store.MatchRow) bool { return r.Status == string(model.MatchRanked) }

// keepPrefiltered stores the local prefilter result of every rerank item still
// pending after a fatal error, so those jobs do not stay unscored just because
// no provider could answer.
func (e *Engine) keepPrefiltered(ctx context.Context, fit *localFitter, pv string, res *Result) {
	for {
		it, ok, err := e.Store.ClaimNextKind(ctx, e.Now(), store.KindRerank)
		if err != nil || !ok {
			return
		}
		var pl rerankPayload
		if json.Unmarshal([]byte(it.Payload), &pl) != nil || pl.Profile != pv {
			continue
		}
		rows, err := e.Store.MatchRows(ctx, []int64{pl.JobID})
		if err != nil || len(rows) == 0 {
			continue
		}
		if hasRank(rows[0]) { // the older score is kept
			res.Skipped++
			e.publish(func(p *model.MatchProgress) { p.Done++ })
			continue
		}
		if err := e.Store.SaveMatch(ctx, pl.JobID, prefiltered(fit, rows[0].Job, pl.Filter, pl.Method, pl.Pre, pv, pl.At)); err == nil {
			res.Prefiltered++
			e.publish(func(p *model.MatchProgress) { p.Done++ })
		}
	}
}

// Resume continues rerank items an earlier process left in the queue. It
// returns how many items it will work on (0 = nothing to do, or a run is
// active). Call it once at startup after the pipeline reset interrupted items.
func (e *Engine) Resume(ctx context.Context) (int, error) {
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return 0, nil
	}
	e.mu.Unlock()
	if _, err := e.Store.ResetRunningKind(ctx, store.KindRerank); err != nil {
		return 0, err
	}
	pend, _, _, _, err := e.Store.QueueCounts(ctx, store.KindRerank)
	if err != nil || pend == 0 {
		return 0, err
	}
	prof, err := e.Profile()
	if err != nil || prof.Empty() || e.LLM == nil {
		return 0, nil // nothing to resume with; items wait for the next run
	}
	rctx, end, ok := e.begin(ctx, model.MatchProgress{Phase: "rerank", Total: pend, ToRerank: pend})
	if !ok {
		return 0, nil
	}
	go func() {
		var res Result
		e.drain(rctx, prof, LoadSettings(rctx, e.Store), profile.MatchVersion(prof), &res)
		res.Total = res.Ranked + res.Failed
		end(res, nil)
	}()
	return pend, nil
}

func (e *Engine) saveUnranked(ctx context.Context, fit *localFitter, top []*cand, pv, at string, res *Result) {
	for _, c := range top {
		if hasRank(c.row) {
			res.Skipped++
			continue
		}
		if err := e.Store.SaveMatch(ctx, c.row.Job.ID, prefiltered(fit, c.row.Job, c.filter, res.Method, c.pre, pv, at)); err != nil {
			slog.Warn("save approximate fit", "job", c.row.Job.ID, "err", err)
			res.Failed++
			continue
		}
		res.Prefiltered++
	}
	e.publish(func(p *model.MatchProgress) { p.Done, p.ToRerank = p.Total, 0 })
}

func (e *Engine) rerankOne(ctx context.Context, task llm.Task, profText string, valid map[string]bool, c *cand, pv, at string, forced bool, scoring ScoringConfig) (store.MatchRecord, error) {
	j := c.row.Job
	if !contract.HasPostingText(j.DescriptionText) {
		return store.MatchRecord{}, llm.PermanentItem(i18n.NewError("match.err.emptyJob", j.Title))
	}
	temp := 0.0
	user := "CANDIDATE PROFILE\n" + profText + "\n\nJOB POSTING\n" + jobPromptText(j)
	resp, err := e.LLM.Run(ctx, task, llm.Request{System: systemPrompt, User: user, Schema: rubricSchema,
		SchemaName: "job_match", MaxTokens: 2200, Temperature: &temp})
	if err != nil {
		return store.MatchRecord{}, err
	}
	var r rubricResult
	if err := json.Unmarshal(resp.JSON, &r); err != nil {
		return store.MatchRecord{}, llm.PermanentItem(fmt.Errorf("decode rubric: %w", err))
	}
	rows := buildRows(r, valid)
	if len(rows) == 0 {
		return store.MatchRecord{}, llm.PermanentItem(i18n.NewError("match.err.noRequirements"))
	}
	score, capped := ScoreWith(rows, scoring)
	gaps := []string{}
	for _, g := range r.Gaps {
		if g = strings.TrimSpace(g); g != "" && len(gaps) < 5 {
			gaps = append(gaps, contract.Clip(g, 120))
		}
	}
	return store.MatchRecord{
		Status: model.MatchRanked, Score: float64(score), Pre: c.pre, Profile: pv, Hash: c.hash, At: at,
		Reasons: model.MatchReasons{
			Filter: c.filter, Method: c.method, Prefilter: c.pre, Rubric: rows, Verdict: contract.Clip(strings.TrimSpace(r.Verdict), 200), Gaps: gaps,
			Capped: capped, Forced: forced && !c.filter.Passed, Provider: resp.Provider, Model: resp.Model, PromptVersion: PromptVersion,
		},
	}, nil
}
