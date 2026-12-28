// Package pipeline runs LLM work in the background through a persistent
// SQLite queue: extraction of structured fields from postings, and manual
// "add by URL". Work is only queued on the user's request (button, filtered
// list, or the auto-extract toggle for newly collected jobs), never for the
// whole database implicitly.
//
// The queue survives restarts: items left "running" by a dead process go
// back to pending at Start, and every item is idempotent (extraction results
// are cached by input hash and applied with merge rules).
package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// SettingAutoExtract is the settings key of the "auto-extract new jobs" toggle.
const SettingAutoExtract = "extraction.auto"

// settingAutoSince is the time from which on jobs count as new for it: when it was
// switched on, or the user stopped a run.
const settingAutoSince = "extraction.auto_since"

// autoLookBack bounds how far back jobs an earlier run left unread are caught up.
const autoLookBack = 7 * 24 * time.Hour

// Pipeline owns the worker pool.
type Pipeline struct {
	Store *store.Store
	LLM   *llm.Manager
	// Workers is the queue concurrency (default 4); the per-provider limit in
	// llm.Manager still applies on top.
	Workers int
	// Emit receives progress snapshots (the "pipeline:progress" event).
	Emit func(model.PipelineProgress)
	Now  func() time.Time
	// RetryDelay is the base delay before a failed item is retried.
	RetryDelay time.Duration

	wake chan struct{}
	mu   sync.Mutex
	last model.PipelineProgress
	cur  map[int64]string // queue id -> job title being processed
	errs string
	// running holds the cancel functions by queue ID; stops counts Cancel calls. queueing
	// keeps an item from being queued between the two halves of a Cancel.
	running    map[int64]context.CancelFunc
	stops      int
	batch      int  // counts what the user or the toggle queued
	stopped    bool // the last batch was cut short
	queueing   sync.Mutex
	publishing sync.Mutex
}

// New builds a pipeline.
func New(st *store.Store, m *llm.Manager) *Pipeline {
	return &Pipeline{Store: st, LLM: m, Workers: 4, Now: time.Now, RetryDelay: 30 * time.Second,
		wake: make(chan struct{}, 1), cur: map[int64]string{}, running: map[int64]context.CancelFunc{}, Emit: func(model.PipelineProgress) {}}
}

// Start resumes interrupted work and launches the workers. It returns
// immediately; the workers stop when ctx is cancelled.
func (p *Pipeline) Start(ctx context.Context) error {
	if err := p.recoverQueue(ctx); err != nil {
		// A full or locked disk must not end the app: the work waits for it.
		slog.Error("pipeline waits for the database", "err", err)
		go func() {
			for p.recoverQueue(ctx) != nil {
				select {
				case <-ctx.Done():
					return
				case <-time.After(30 * time.Second):
				}
			}
			p.startWorkers(ctx)
		}()
	} else {
		p.startWorkers(ctx)
	}
	go func() { // wake periodically so scheduled retries are picked up
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				p.kick()
			}
		}
	}()
	p.publish(ctx)
	p.kick()
	return nil
}

func (p *Pipeline) kick() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *Pipeline) worker(ctx context.Context) {
	for {
		it, ok, err := p.Store.ClaimNext(ctx, p.Now())
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("pipeline claim", "err", err)
		}
		if !ok || err != nil {
			select {
			case <-ctx.Done():
				return
			case <-p.wake:
			case <-time.After(2 * time.Second):
			}
			continue
		}
		p.kick() // there may be more work for the other workers
		p.process(ctx, it)
	}
}

func (p *Pipeline) process(ctx context.Context, it store.QueueItem) {
	p.publish(ctx)
	one, cancel := context.WithCancel(ctx)
	defer cancel()
	p.mu.Lock()
	p.running[it.ID] = cancel
	batch := p.batch
	p.mu.Unlock()
	rev := p.LLM.Revision()
	defer func() {
		p.mu.Lock()
		delete(p.running, it.ID)
		p.mu.Unlock()
	}()
	if ok, err := p.Store.ItemExists(ctx, it.ID); err == nil && !ok {
		return // stopped just after it was claimed
	}
	err := p.handle(one, it)
	if ctx.Err() != nil {
		return // shutting down: the item stays "running" and is resumed on next start
	}
	if one.Err() != nil {
		p.publish(ctx) // stopped by the user: the item is gone
		return
	}
	bg := context.WithoutCancel(ctx)
	if err == nil {
		p.settle(ctx, func() error { return p.Store.CompleteItem(bg, it.ID) })
	} else {
		var retryAt time.Time
		// A refused key or an empty balance is no better in a minute.
		if !llm.IsPermanent(err) && providerFault(err) != store.ProviderRejected {
			retryAt = p.Now().Add(p.RetryDelay * time.Duration(it.Attempts))
		}
		final := false
		p.settle(ctx, func() (ferr error) { final, ferr = p.Store.FailItem(bg, it, err.Error(), retryAt); return ferr })
		p.mu.Lock()
		p.errs = err.Error()
		p.mu.Unlock()
		if final && it.Kind == store.KindExtract {
			var pl extractPayload
			if json.Unmarshal([]byte(it.Payload), &pl) == nil {
				if code := providerFault(err); code != 0 {
					p.settle(ctx, func() error { return p.Store.SetExtractionProviderFailed(bg, pl.JobID, err.Error(), code) })
					if code == store.ProviderRejected && p.LLM.Revision() == rev {
						p.dropWaiting(bg, batch)
					}
				} else {
					p.settle(ctx, func() error { return p.Store.SetExtractionStatus(bg, pl.JobID, model.ExtractionFailed, err.Error()) })
				}
			}
		}
	}
	p.publish(ctx)
	p.kick()
}

// settle writes the outcome of an item. While the database cannot be written
// (full disk, locked by another program) it tries again until the app closes:
// an item left "running" would block its job and the autopilot until a restart.
func (p *Pipeline) settle(ctx context.Context, write func() error) {
	for {
		err := write()
		if err == nil || errors.Is(err, store.ErrNotFound) {
			return
		}
		slog.Error("pipeline item state", "err", err)
		select {
		case <-ctx.Done():
			return // resumed on the next start
		case <-time.After(2 * time.Second):
		}
	}
}

// llmError marks an error returned by the provider call of ExtractJob.
type llmError struct{ error }

func (e llmError) Unwrap() error { return e.error }

// providerFault tells a provider problem (0 = none) from a problem of the
// posting, such as an answer that stays invalid.
func providerFault(err error) int {
	var l llmError
	if !errors.As(err, &l) || llm.IsItemError(err) {
		return 0
	}
	switch llm.FaultOf(err) {
	case llm.FaultRejected:
		return store.ProviderRejected
	case llm.FaultDown:
		return store.ProviderDown
	}
	return 0
}

type extractPayload struct {
	JobID int64 `json:"jobId"`
	Away  bool  `json:"away,omitempty"` // hidden or merged already when it was queued
}

func (p *Pipeline) handle(ctx context.Context, it store.QueueItem) error {
	switch it.Kind {
	case store.KindExtract:
		var pl extractPayload
		if err := json.Unmarshal([]byte(it.Payload), &pl); err != nil {
			return llm.Permanent(err)
		}
		if away, err := p.Store.PutAway(ctx, pl.JobID); err == nil && away && !pl.Away {
			return p.Store.ReleaseJob(ctx, pl.JobID)
		}
		return p.ExtractJob(ctx, it.ID, pl.JobID)
	}
	return llm.Permanent(fmt.Errorf("unknown queue kind %q", it.Kind))
}

// ExtractJob runs the extraction of one job and applies the result. queueID
// is only used to label progress (0 when called directly).
func (p *Pipeline) ExtractJob(ctx context.Context, queueID, jobID int64) error {
	for try := 0; ; try++ {
		renamed, err := p.extractOnce(ctx, queueID, jobID, try < 2)
		if !renamed {
			return err
		}
	}
}

// extractOnce is one attempt. renamed: the board replaced the posting during
// the call (only checked when check is set) and nothing was stored.
func (p *Pipeline) extractOnce(ctx context.Context, queueID, jobID int64, check bool) (renamed bool, err error) {
	in, err := p.Store.ExtractionInputFor(ctx, jobID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, llm.Permanent(err) // job vanished
		}
		return false, err
	}
	if queueID != 0 {
		p.mu.Lock()
		p.cur[queueID] = in.Title
		p.mu.Unlock()
		defer func() {
			p.mu.Lock()
			delete(p.cur, queueID)
			p.mu.Unlock()
		}()
	}
	if !contract.HasPostingText(in.Description) {
		return false, llm.Permanent(i18n.NewError("pipeline.thePostingTextIsEmpty"))
	}
	temp := 0.0
	resp, err := p.LLM.Run(ctx, llm.Task{Class: llm.ClassBulk, Name: "extract", PromptVersion: ExtractVersion, Validate: validateExtraction},
		llm.Request{System: systemPrompt, User: BuildPrompt(in), Schema: extractionSchema, SchemaName: "job_extraction", MaxTokens: 1800, Temperature: &temp})
	if err != nil {
		return false, llmError{err}
	}
	var e Extraction
	if err := json.Unmarshal(resp.JSON, &e); err != nil {
		return false, llm.Permanent(fmt.Errorf("decode extraction: %w", err))
	}
	patch, dropped := BuildPatch(e, in.Title+"\n"+in.Description, p.Now())
	if len(dropped) > 0 {
		slog.Info("extraction dropped unverified fields", "job", jobID, "fields", dropped)
	}
	// The answer is paid for: keep it even when the app is closing.
	ctx = context.WithoutCancel(ctx)
	if check {
		if now, err := p.Store.ExtractionInputFor(ctx, jobID); err == nil && now.Title != in.Title {
			return true, nil
		}
	}
	return false, p.Store.ApplyExtraction(ctx, jobID, patch, model.FormatTime(p.Now()))
}

// CanExtract is the error that keeps every reading from being queued: no provider is chosen.
func (p *Pipeline) CanExtract(ctx context.Context) error {
	_, err := p.LLM.Route(ctx, llm.ClassBulk)
	return err
}

// EnqueueExtraction queues extraction for the given jobs, skipping ones
// already queued. A finished one is read again: the cache answers unless its
// text changed. It returns how many were queued.
//
// The force parameter is intentionally unread: re-queueing a finished job is
// unconditional here because store.Enqueue owns that reset ("a done or failed
// key is reset to pending"), and the force that genuinely changes behavior
// lives one level up, in store.ExtractionTargets (EnqueueFiltered's selection
// step). The parameter stays in the signature for the callers that still pass
// it — services.PipelineService.ExtractJobs (a wails binding that cannot be
// regenerated) and autopilot.Extractor. TestR18CFailedRereadKeepsDone locks
// this contract: force=false still re-queues a done job.
func (p *Pipeline) EnqueueExtraction(ctx context.Context, ids []int64, _ bool, priority int) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	if _, err := p.LLM.Route(ctx, llm.ClassBulk); err != nil {
		return 0, err // no provider chosen: tell the user instead of queueing doomed work
	}
	// One posting that joins the last calls of a batch that was cut short does not undo that.
	anew := priority != store.PriorityUserSingle && priority != store.PriorityAutopilot
	if pend, run, _, _, err := p.Store.QueueCounts(ctx, store.KindExtract); err == nil && pend+run == 0 {
		anew = true
		// New batch: counters start from zero.
		_ = p.Store.PurgeFinished(ctx, store.KindExtract)
		_ = p.Store.PurgeFailed(ctx, store.KindExtract)
	}
	n := 0
	p.mu.Lock()
	if priority != store.PriorityAutopilot {
		p.batch++
	}
	stops := p.stops
	p.mu.Unlock()
	add := func(id int64) (more bool, err error) {
		p.queueing.Lock()
		defer p.queueing.Unlock()
		p.mu.Lock()
		stopped := p.stops != stops
		p.mu.Unlock()
		if stopped && priority != store.PriorityAutopilot {
			return false, nil
		}
		away, _ := p.Store.PutAway(ctx, id)
		payload, _ := json.Marshal(extractPayload{JobID: id, Away: away})
		ok, err := p.Store.Enqueue(ctx, store.KindExtract, store.QueueKey(store.KindExtract, id), string(payload), priority)
		if err == nil && ok {
			n++
			p.mu.Lock()
			p.stopped = p.stopped && !anew
			p.mu.Unlock()
			_ = p.Store.MarkExtractionQueued(ctx, id, store.QueueKey(store.KindExtract, id))
		}
		return err == nil, err
	}
	for _, id := range ids {
		if more, err := add(id); err != nil {
			return n, err
		} else if !more {
			break // the user stopped it while the list was still being queued
		}
	}
	p.publish(ctx)
	p.kick()
	return n, nil
}

// Cancel stops the extraction the user or the auto-extract toggle queued: calls under
// way are cut off, waiting jobs go back to the status they had. What the autopilot
// queued stays, it has its own budget and switch.
func (p *Pipeline) Cancel(ctx context.Context) error {
	p.queueing.Lock()
	defer p.queueing.Unlock()
	ids, err := p.Store.StopItems(ctx, store.KindExtract, store.PriorityAutopilot)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.stops++
	p.stopped = p.stopped || len(ids) > 0
	for _, id := range ids {
		if stop := p.running[id]; stop != nil {
			stop()
		}
	}
	p.mu.Unlock()
	if len(ids) > 0 { // the next fetch does not start them again
		_ = p.Store.SetSetting(ctx, settingAutoSince, model.FormatTime(p.Now()))
	}
	_, err = p.Store.ReleaseQueuedJobs(ctx)
	p.publish(ctx)
	return err
}

// dropWaiting ends the batch after the provider refused a call: a refused key or an empty
// balance is the same for the rest, which goes back to the status it had. The autopilot
// has a budget and pauses of its own. When more was queued since the refused call began the
// user may have stored another key: then the rest has to find out for itself.
func (p *Pipeline) dropWaiting(ctx context.Context, batch int) {
	p.queueing.Lock()
	defer p.queueing.Unlock()
	p.mu.Lock()
	if p.batch != batch {
		p.mu.Unlock()
		return
	}
	p.stops++ // the list may still be on its way into the queue
	p.mu.Unlock()
	n, err := p.Store.DropWaiting(ctx, store.KindExtract, store.PriorityAutopilot, store.PriorityUserSingle)
	if n > 0 {
		p.mu.Lock()
		p.stopped = true
		p.mu.Unlock()
	}
	if err == nil {
		_, err = p.Store.ReleaseQueuedJobs(ctx)
	}
	if err != nil {
		slog.Error("pipeline stop after a refusal", "err", err)
	}
}

// EnqueueFiltered queues extraction for every job matching f (max limit).
func (p *Pipeline) EnqueueFiltered(ctx context.Context, f model.JobFilter, force bool, limit int) (int, error) {
	ids, err := p.Store.ExtractionTargets(ctx, f, force, limit)
	if err != nil {
		return 0, err
	}
	return p.EnqueueExtraction(ctx, ids, force, store.PriorityBackground)
}

// AutoExtractEnabled reports the "auto-extract new jobs" setting.
func (p *Pipeline) AutoExtractEnabled(ctx context.Context) bool {
	v, err := p.Store.GetSetting(ctx, SettingAutoExtract)
	return err == nil && v == "1"
}

// SetAutoExtract stores the toggle.
func (p *Pipeline) SetAutoExtract(ctx context.Context, on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	if on && !p.AutoExtractEnabled(ctx) {
		if err := p.Store.SetSetting(ctx, settingAutoSince, model.FormatTime(p.Now())); err != nil {
			return err
		}
	}
	return p.Store.SetSetting(ctx, SettingAutoExtract, v)
}

// AutoSince is the time from which on jobs are extracted automatically after a run that
// started at run: also what earlier runs left, because they brought too many or the
// provider failed.
func (p *Pipeline) AutoSince(ctx context.Context, run string) string {
	since, err := p.Store.GetSetting(ctx, settingAutoSince)
	if err != nil || since == "" { // switched on by an older version
		_ = p.Store.SetSetting(ctx, settingAutoSince, run)
		return run
	}
	return min(run, max(since, model.FormatTime(p.Now().Add(-autoLookBack))))
}

// Progress returns the current queue snapshot.
func (p *Pipeline) Progress(ctx context.Context) model.PipelineProgress {
	pend, run, done, failed, err := p.Store.QueueCounts(ctx, store.KindExtract)
	if err != nil {
		return model.PipelineProgress{}
	}
	pr := model.PipelineProgress{Pending: pend, Running: run, Done: done, Failed: failed,
		Total: pend + run + done + failed, Active: pend+run > 0}
	stoppable, retrying, waitErr, err := p.Store.QueueWaits(ctx, store.KindExtract, store.PriorityAutopilot)
	if err == nil {
		pr.Stoppable, pr.Retrying = stoppable, retrying
	}
	p.mu.Lock()
	pr.Stopped = p.stopped
	if pr.LastError = p.errs; retrying > 0 {
		pr.LastError = waitErr
	}
	for _, t := range p.cur {
		pr.Current = t
		break
	}
	p.mu.Unlock()
	return pr
}

// publish sends the counts one at a time: a worker that read them earlier must not send
// them later, or the last word would be "running" when everything is done.
func (p *Pipeline) publish(ctx context.Context) {
	p.publishing.Lock()
	defer p.publishing.Unlock()
	pr := p.Progress(context.WithoutCancel(ctx))
	p.mu.Lock()
	p.last = pr
	p.mu.Unlock()
	if p.Emit != nil {
		p.Emit(pr)
	}
}

// recoverQueue puts what the last run left unfinished back in the queue. Only
// before the workers start: it cannot tell their items from interrupted ones.
func (p *Pipeline) recoverQueue(ctx context.Context) error {
	if n, err := p.Store.ResetRunning(ctx); err != nil {
		return err
	} else if n > 0 {
		slog.Info("pipeline resumed interrupted items", "count", n)
	}
	if n, err := p.Store.ReleaseQueuedJobs(ctx); err != nil {
		return err
	} else if n > 0 {
		slog.Info("pipeline released jobs without a queue item", "count", n)
	}
	return nil
}

func (p *Pipeline) startWorkers(ctx context.Context) {
	workers := p.Workers
	if workers <= 0 {
		workers = 4
	}
	for range workers {
		go p.worker(ctx)
	}
}
