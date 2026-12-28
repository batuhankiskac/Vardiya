package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// ErrNoSetting is returned by GetSetting for a missing key. It aliases the
// model sentinel (see model/errors.go) so the llm port and store callers share
// one error identity.
var ErrNoSetting = model.ErrNoSetting

// GetSetting reads one settings value.
func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoSetting
	}
	return v, err
}

// SetSetting writes one settings value.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// Providers lists configured LLM providers in display order.
func (s *Store) Providers(ctx context.Context) ([]model.ProviderConfig, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, kind, preset, base_url, model, cli_path, max_concurrency
		FROM providers ORDER BY sort, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ProviderConfig{}
	for rows.Next() {
		var p model.ProviderConfig
		if err := rows.Scan(&p.ID, &p.Name, &p.Kind, &p.Preset, &p.BaseURL, &p.Model, &p.CLIPath, &p.MaxConcurrency); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Provider returns one provider config.
func (s *Store) Provider(ctx context.Context, id string) (model.ProviderConfig, error) {
	var p model.ProviderConfig
	err := s.db.QueryRowContext(ctx, `SELECT id, name, kind, preset, base_url, model, cli_path, max_concurrency
		FROM providers WHERE id = ?`, id).Scan(&p.ID, &p.Name, &p.Kind, &p.Preset, &p.BaseURL, &p.Model, &p.CLIPath, &p.MaxConcurrency)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// SaveProvider inserts or updates a provider (never its API key).
func (s *Store) SaveProvider(ctx context.Context, p model.ProviderConfig) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO providers(id, name, kind, preset, base_url, model, cli_path, max_concurrency, sort)
		VALUES (?,?,?,?,?,?,?,?, (SELECT COALESCE(MAX(sort),0)+1 FROM providers))
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, kind=excluded.kind, preset=excluded.preset,
			base_url=excluded.base_url, model=excluded.model, cli_path=excluded.cli_path, max_concurrency=excluded.max_concurrency`,
		p.ID, p.Name, p.Kind, p.Preset, p.BaseURL, p.Model, p.CLIPath, p.MaxConcurrency)
	return err
}

// DeleteProvider removes a provider config. Usage history is kept.
func (s *Store) DeleteProvider(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM providers WHERE id = ?`, id)
	return err
}

// LogUsage appends one call (or cache hit) to llm_usage.
func (s *Store) LogUsage(ctx context.Context, u model.UsageRecord) error {
	if u.TS == "" {
		u.TS = model.FormatTime(time.Now())
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO llm_usage(ts, provider_id, model, task, tokens_in, tokens_out, cost_usd,
		cost_known, duration_ms, ok, cache_hit, error) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		u.TS, u.ProviderID, u.Model, u.Task, u.TokensIn, u.TokensOut, u.CostUSD, b2i(u.CostKnown), u.DurationMs,
		b2i(u.OK), b2i(u.CacheHit), u.Error)
	return err
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// UsageSummary aggregates llm_usage per provider and model.
func (s *Store) UsageSummary(ctx context.Context) ([]model.UsageSummary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT provider_id, model,
		SUM(cache_hit = 0), SUM(cache_hit = 1), SUM(ok = 0),
		COALESCE(SUM(tokens_in),0), COALESCE(SUM(tokens_out),0),
		COALESCE(SUM(CASE WHEN cost_known = 1 THEN cost_usd ELSE 0 END),0),
		COALESCE(MAX(cost_known),0)
		FROM llm_usage GROUP BY provider_id, model ORDER BY provider_id, model`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.UsageSummary{}
	for rows.Next() {
		var u model.UsageSummary
		var known int
		if err := rows.Scan(&u.ProviderID, &u.Model, &u.Calls, &u.CacheHits, &u.Errors, &u.TokensIn, &u.TokensOut, &u.CostUSD, &known); err != nil {
			return nil, err
		}
		u.CostKnown = known == 1
		out = append(out, u)
	}
	return out, rows.Err()
}

// CacheGet returns a cached LLM response body.
func (s *Store) CacheGet(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT response FROM llm_cache WHERE cache_key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

// CachePut stores a cached LLM response body.
func (s *Store) CachePut(ctx context.Context, key, task, response string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO llm_cache(cache_key, task, response, created_at) VALUES (?,?,?,?)
		ON CONFLICT(cache_key) DO UPDATE SET response = excluded.response, created_at = excluded.created_at`,
		key, task, response, model.FormatTime(time.Now()))
	return err
}

// --- job queue ---

// Queue states.
const (
	QueuePending = "pending"
	QueueRunning = "running"
	QueueDone    = "done"
	QueueFailed  = "failed"
)

// QueueItem is one row of job_queue.
type QueueItem struct {
	ID          int64
	Kind        string
	Key         string
	Payload     string
	Attempts    int
	MaxAttempts int
}

// Queue priorities. claim drains job_queue ORDER BY priority DESC, so a
// higher value is worked first. The numbers are persisted in existing
// databases: never renumber a level, only append new ones.
//
// The levels name who asked for the work:
const (
	// PriorityBackground is automatic work nobody waits on directly:
	// the auto-extract toggle, filtered batches and match reranks.
	PriorityBackground = 0
	// PriorityAutopilot is extraction queued by the autopilot funnel.
	PriorityAutopilot = 3
	// PriorityUserBatch is a batch the user queued by hand ("Ayrıştır").
	PriorityUserBatch = 5
	// PriorityUserSingle is one job the user just added ("URL ile ekle",
	// an alert e-mail): it jumps ahead of every batch.
	PriorityUserSingle = 10
)

// QueueKey builds the job_queue key of a per-job work item: "<kind>:<id>"
// ("extract:42", "rerank:42"). Every writer and reader of queue keys goes
// through this helper so the format has one owner: Enqueue stores exactly
// what callers built with it, and the store's own SQL matches the same
// shape (see MarkExtractionQueued).
func QueueKey(kind string, id int64) string { return kind + ":" + strconv.FormatInt(id, 10) }

// Enqueue adds a unit of work. A key that is already pending or running is
// left alone (returns false); a done or failed key is reset to pending.
func (s *Store) Enqueue(ctx context.Context, kind, key, payload string, priority int) (bool, error) {
	now := model.FormatTime(time.Now())
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var state string
	err = tx.QueryRowContext(ctx, `SELECT state FROM job_queue WHERE key = ?`, key).Scan(&state)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := tx.ExecContext(ctx, `INSERT INTO job_queue(kind, key, payload, state, priority, next_run_at, created_at, updated_at)
			VALUES (?,?,?,'pending',?, '', ?, ?)`, kind, key, payload, priority, now, now); err != nil {
			return false, err
		}
	case err != nil:
		return false, err
	case state == QueuePending || state == QueueRunning:
		// It waits with what is known now; one under way keeps what it began with.
		if _, err := tx.ExecContext(ctx, `UPDATE job_queue SET payload = ? WHERE key = ? AND state = 'pending'`, payload, key); err != nil {
			return false, err
		}
		return false, tx.Commit()
	default:
		if _, err := tx.ExecContext(ctx, `UPDATE job_queue SET state='pending', attempts=0, last_error='', payload=?, priority=?,
			next_run_at='', updated_at=? WHERE key = ?`, payload, priority, now, key); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

// Queue kinds. A job_queue row is claimed per kind, and the kind is part
// of the queue key (see QueueKey).
const (
	// KindExtract is the queue kind of posting extraction, claimed by the
	// generic pipeline workers (ClaimNext).
	KindExtract = "extract"
	// KindRerank is the queue kind of match reranking. It is claimed only by
	// match.Engine (ClaimNextKind); ClaimNext never hands it to the generic
	// pipeline workers.
	KindRerank = "rerank"
)

// ClaimNext atomically moves the best runnable pending item of any kind
// except KindRerank to running. It returns (zero, false) when nothing is
// runnable now.
func (s *Store) ClaimNext(ctx context.Context, now time.Time) (QueueItem, bool, error) {
	return s.claim(ctx, now, "", KindRerank)
}

// ClaimNextKind is ClaimNext restricted to one kind.
func (s *Store) ClaimNextKind(ctx context.Context, now time.Time, kind string) (QueueItem, bool, error) {
	return s.claim(ctx, now, kind, "")
}

// claim picks the best runnable pending item; kind selects one kind when set,
// except excludes one kind when set. Retries are minutes away: a later time was
// saved while the clock was wrong and does not count.
func (s *Store) claim(ctx context.Context, now time.Time, kind, except string) (QueueItem, bool, error) {
	nowS := model.FormatTime(now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return QueueItem{}, false, err
	}
	defer tx.Rollback()
	var it QueueItem
	err = tx.QueryRowContext(ctx, `SELECT id, kind, key, payload, attempts, max_attempts FROM job_queue
		WHERE state = 'pending' AND (next_run_at <= ? OR next_run_at > ?) AND (? = '' OR kind = ?) AND kind <> ? ORDER BY priority DESC, id LIMIT 1`,
		nowS, model.FormatTime(now.Add(time.Hour)), kind, kind, except).Scan(
		&it.ID, &it.Kind, &it.Key, &it.Payload, &it.Attempts, &it.MaxAttempts)
	if errors.Is(err, sql.ErrNoRows) {
		return it, false, nil
	}
	if err != nil {
		return it, false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job_queue SET state='running', attempts=attempts+1, updated_at=? WHERE id = ?`, nowS, it.ID); err != nil {
		return it, false, err
	}
	it.Attempts++
	return it, true, tx.Commit()
}

// CompleteItem marks an item done. It returns ErrNotFound when no row was
// updated (the item was deleted or purged): a worker that finishes after its
// run was cancelled must not silently succeed.
func (s *Store) CompleteItem(ctx context.Context, id int64) error {
	r, err := s.db.ExecContext(ctx, `UPDATE job_queue SET state='done', last_error='', updated_at=? WHERE id = ?`,
		model.FormatTime(time.Now()), id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// FailItem records an error. When retryAt is non-zero and attempts remain the
// item goes back to pending (retried at retryAt); otherwise it is failed.
// It returns whether the item is final (failed). Like CompleteItem it returns
// ErrNotFound when no row was updated, so a worker reporting into a cancelled
// run is told its item is gone instead of silently succeeding.
func (s *Store) FailItem(ctx context.Context, it QueueItem, errMsg string, retryAt time.Time) (final bool, err error) {
	state, next := QueueFailed, ""
	if !retryAt.IsZero() && it.Attempts < it.MaxAttempts {
		state, next = QueuePending, model.FormatTime(retryAt)
	}
	r, err := s.db.ExecContext(ctx, `UPDATE job_queue SET state=?, last_error=?, next_run_at=?, updated_at=? WHERE id = ?`,
		state, errMsg, next, model.FormatTime(time.Now()), it.ID)
	if err != nil {
		return false, err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return false, ErrNotFound
	}
	return state == QueueFailed, nil
}

// ResetRunning moves items left in "running" by a previous process back to
// pending, so a restart resumes them. Being cut off is no failed attempt.
func (s *Store) ResetRunning(ctx context.Context) (int, error) {
	r, err := s.db.ExecContext(ctx, `UPDATE job_queue SET state='pending', attempts=MAX(0, attempts-1), updated_at=? WHERE state='running'`,
		model.FormatTime(time.Now()))
	if err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	return int(n), nil
}

// ReleaseQueuedJobs makes jobs readable again that say "queued" while nothing waits
// for them: the app was cut off between the outcome of the item and that of the job.
func (s *Store) ReleaseQueuedJobs(ctx context.Context) (int64, error) {
	r, err := s.db.ExecContext(ctx, `UPDATE jobs SET extraction_status = CASE WHEN COALESCE(extracted_at, '') <> '' THEN ? WHEN COALESCE(extraction_error, '') <> '' THEN ? ELSE ? END
		WHERE extraction_status = ? AND 'extract:' || id NOT IN (SELECT key FROM job_queue WHERE kind = ? AND state IN (?, ?))`,
		model.ExtractionDone, model.ExtractionFailed, model.ExtractionNone, model.ExtractionQueued, KindExtract, QueuePending, QueueRunning)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

// ReleaseJob is ReleaseQueuedJobs for one job whose item is dropped by its worker.
func (s *Store) ReleaseJob(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE jobs SET extraction_status = CASE WHEN COALESCE(extracted_at, '') <> '' THEN ? WHEN COALESCE(extraction_error, '') <> '' THEN ? ELSE ? END
		WHERE extraction_status = ? AND id = ?`, model.ExtractionDone, model.ExtractionFailed, model.ExtractionNone, model.ExtractionQueued, id)
	return err
}

// PutAway reports a job the user hid or merged into another one. Work that waits for it
// costs money and is dropped, unless it was so when the work was asked for.
func (s *Store) PutAway(ctx context.Context, id int64) (away bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM jobs WHERE id = ?1 AND user_state = ?2) OR EXISTS (SELECT 1 FROM job_merges WHERE job_id = ?1)`, id, model.StateHidden).Scan(&away)
	return away, err
}

// ResetRunningKind is ResetRunning for one kind.
func (s *Store) ResetRunningKind(ctx context.Context, kind string) (int, error) {
	r, err := s.db.ExecContext(ctx, `UPDATE job_queue SET state='pending', attempts=MAX(0, attempts-1), updated_at=? WHERE state='running' AND kind = ?`,
		model.FormatTime(time.Now()), kind)
	if err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	return int(n), nil
}

// DeleteUnfinished removes pending and running items of a kind (the user
// cancelled the work, or it can no longer succeed).
func (s *Store) DeleteUnfinished(ctx context.Context, kind string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM job_queue WHERE state IN ('pending','running') AND kind = ?`, kind)
	return err
}

// StopItems removes the pending and running items of a kind, except those of the
// priority keep, and returns their IDs.
func (s *Store) StopItems(ctx context.Context, kind string, keep int) (ids []int64, err error) {
	rows, err := s.db.QueryContext(ctx, `DELETE FROM job_queue WHERE state IN ('pending','running') AND kind = ? AND priority <> ? RETURNING id`, kind, keep)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return ids, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// DropWaiting removes the items of a kind that nobody has begun, except those of the two
// priorities, and says how many.
func (s *Store) DropWaiting(ctx context.Context, kind string, keep, keep2 int) (int64, error) {
	r, err := s.db.ExecContext(ctx, `DELETE FROM job_queue WHERE state = 'pending' AND kind = ? AND priority NOT IN (?, ?)`, kind, keep, keep2)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

// DropPending removes the items of a kind and priority that nobody has begun, and returns
// their keys.
func (s *Store) DropPending(ctx context.Context, kind string, priority int) (keys []string, err error) {
	rows, err := s.db.QueryContext(ctx, `DELETE FROM job_queue WHERE state = 'pending' AND kind = ? AND priority = ? RETURNING key`, kind, priority)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return keys, err
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

// ItemExists reports whether a queue item is still there.
func (s *Store) ItemExists(ctx context.Context, id int64) (ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM job_queue WHERE id = ?)`, id).Scan(&ok)
	return ok, err
}

// QueueWaits says how many unfinished items of a kind have a priority other than keep,
// how many wait for another try after an error, and the latest of these errors.
func (s *Store) QueueWaits(ctx context.Context, kind string, keep int) (stoppable, retrying int, lastErr string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FILTER (WHERE priority <> ?2), COUNT(*) FILTER (WHERE state = 'pending' AND last_error <> ''),
		COALESCE((SELECT last_error FROM job_queue WHERE kind = ?1 AND state = 'pending' AND last_error <> '' ORDER BY updated_at DESC, id DESC LIMIT 1), '')
		FROM job_queue WHERE kind = ?1 AND state IN ('pending','running')`, kind, keep).Scan(&stoppable, &retrying, &lastErr)
	return
}

// RetryError is the error of an item that waits for another try, "" when it does not.
func (s *Store) RetryError(ctx context.Context, key string) string {
	var e string
	_ = s.db.QueryRowContext(ctx, `SELECT last_error FROM job_queue WHERE key = ? AND state = 'pending'`, key).Scan(&e)
	return e
}

// DeletePending removes the waiting item with this key, if any.
func (s *Store) DeletePending(ctx context.Context, kind, key string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM job_queue WHERE state = 'pending' AND kind = ? AND key = ?`, kind, key)
	return err
}

// DeleteItem removes one queue item.
func (s *Store) DeleteItem(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM job_queue WHERE id = ?`, id)
	return err
}

// QueueCounts returns counts per state for one kind ("" = all kinds).
func (s *Store) QueueCounts(ctx context.Context, kind string) (pending, running, done, failed int, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT state, COUNT(*) FROM job_queue WHERE (? = '' OR kind = ?) GROUP BY state`, kind, kind)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int
		if err = rows.Scan(&st, &n); err != nil {
			return
		}
		switch st {
		case QueuePending:
			pending = n
		case QueueRunning:
			running = n
		case QueueDone:
			done = n
		case QueueFailed:
			failed = n
		}
	}
	err = rows.Err()
	return
}

// QueueActive reports whether the key still waits or runs (pending or
// running). It is the reader side of Enqueue's de-duplication: a key that
// is already active is not queued again, and a caller waiting on its work
// can tell whether the queue still holds it.
func (s *Store) QueueActive(ctx context.Context, key string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM job_queue WHERE key = ? AND state IN (?, ?)`,
		key, QueuePending, QueueRunning).Scan(&n)
	return n > 0, err
}

// PurgeFinished deletes done items so the "done" counter starts from zero
// for the next batch. Failed items are kept for inspection.
func (s *Store) PurgeFinished(ctx context.Context, kind string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM job_queue WHERE state='done' AND kind = ?`, kind)
	return err
}

// PurgeFailed deletes failed items of a kind (a new batch starts clean; the
// per-job error stays in jobs.extraction_error).
func (s *Store) PurgeFailed(ctx context.Context, kind string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM job_queue WHERE state='failed' AND kind = ?`, kind)
	return err
}

// --- url_state / source_runs (sitemap-driven sources) ---

// URLState is the last known state of one sitemap URL.
type URLState struct {
	URL       string
	Source    string
	Kind      string
	Lastmod   string
	FetchedAt string
	JobID     int64
	Status    string
	Error     string // of the last reading
}

// URLStates returns every known URL of a source.
func (s *Store) URLStates(ctx context.Context, source string) (map[string]URLState, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT url, source, kind, lastmod, fetched_at, job_id, status, error FROM url_state WHERE source = ?`, source)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]URLState{}
	for rows.Next() {
		var u URLState
		if err := rows.Scan(&u.URL, &u.Source, &u.Kind, &u.Lastmod, &u.FetchedAt, &u.JobID, &u.Status, &u.Error); err != nil {
			return nil, err
		}
		out[u.URL] = u
	}
	return out, rows.Err()
}

// SaveURLState upserts one URL's state.
func (s *Store) SaveURLState(ctx context.Context, u URLState, errMsg string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO url_state(url, source, kind, lastmod, fetched_at, job_id, status, error)
		VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT(url) DO UPDATE SET kind=excluded.kind, lastmod=excluded.lastmod, fetched_at=excluded.fetched_at,
			job_id=excluded.job_id, status=excluded.status, error=excluded.error`,
		u.URL, u.Source, u.Kind, u.Lastmod, u.FetchedAt, u.JobID, u.Status, errMsg)
	return err
}

// RecordSourceRun stores the outcome of a sitemap-source run.
func (s *Store) RecordSourceRun(ctx context.Context, source string, errMsg string, fetched, newJobs int) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO source_runs(source, last_run_at, last_error, last_fetched, last_new)
		VALUES (?,?,?,?,?) ON CONFLICT(source) DO UPDATE SET last_run_at=excluded.last_run_at,
		last_error=excluded.last_error, last_fetched=excluded.last_fetched, last_new=excluded.last_new`,
		source, model.FormatTime(time.Now()), errMsg, fetched, newJobs)
	return err
}

// SourceRunInfo is the status row of a sitemap-driven source.
type SourceRunInfo struct {
	LastRunAt   string
	LastError   string
	LastFetched int
	LastNew     int
	Jobs        int
	Open        int
}

// SourceRun returns run info plus job counts for a source id.
func (s *Store) SourceRun(ctx context.Context, source string) (SourceRunInfo, error) {
	var r SourceRunInfo
	// The run row and the job counts are one logical read; run both in a
	// single short transaction so a concurrent commit cannot tear them (the
	// pool has only one connection — nothing else may run while it is open).
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT last_run_at, last_error, last_fetched, last_new FROM source_runs WHERE source = ?`, source).
		Scan(&r.LastRunAt, &r.LastError, &r.LastFetched, &r.LastNew)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return r, err
	}
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(closed = 0),0) FROM jobs WHERE source = ?`, source).Scan(&r.Jobs, &r.Open)
	if err != nil {
		return r, err
	}
	return r, tx.Commit()
}

// UpsertJobs stores jobs without closing anything (incremental sources:
// the listing is partial by design). Returns inserted and updated counts and
// the id of each job in input order.
func (s *Store) UpsertJobs(ctx context.Context, seenAt string, jobs []model.Job) (ids []int64, inserted int, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	listed := listedKeys(jobs)
	var left []int64
	for i := range jobs {
		j := &jobs[i]
		if err := followRetitle(ctx, tx, j, listed, seenAt); err != nil {
			return nil, 0, err
		}
		id, ins, err := upsertJob(ctx, tx, j, seenAt)
		if err != nil {
			return nil, 0, err
		}
		if ins {
			inserted++
		}
		postings := j.Postings
		if len(postings) == 0 {
			postings = []model.Posting{{Source: j.Source, SourceID: j.SourceID, URL: j.URL, ApplyURL: j.ApplyURL}}
		}
		old, err := savePostings(ctx, tx, j.CompanySlug, id, postings, seenAt)
		if err != nil {
			return nil, 0, err
		}
		left = append(left, old...)
		if err := indexJob(ctx, tx, id, j); err != nil {
			return nil, 0, err
		}
		if err := reopenMerged(ctx, tx, `c.id = ?`, id); err != nil {
			return nil, 0, err
		}
		ids = append(ids, id)
	}
	if err := closeLeft(ctx, tx, left); err != nil {
		return nil, 0, err
	}
	return ids, inserted, tx.Commit()
}

// CloseJob marks a job's postings with this source URL inactive and closes
// the job when no active posting is left (the page is gone or expired).
func (s *Store) CloseJobByURL(ctx context.Context, source, url string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE job_sources SET active = 0 WHERE source = ? AND url = ?`, source, url); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET `+closeJob+` WHERE closed = 0
		AND id IN (SELECT job_id FROM job_sources WHERE source = ? AND url = ?)
		`+noActivePosting, source, url); err != nil {
		return err
	}
	if err := followMerged(ctx, tx, `c.id IN (SELECT job_id FROM job_sources WHERE source = ? AND url = ?)`, source, url); err != nil {
		return err
	}
	return tx.Commit()
}
