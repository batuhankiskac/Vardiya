package autopilot

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Extractor queues extraction (implemented by *pipeline.Pipeline).
type Extractor interface {
	EnqueueExtraction(ctx context.Context, ids []int64, force bool, priority int) (int, error)
}

// Matcher runs a bounded rerank (implemented by *match.Engine).
type Matcher interface {
	RunExclusive(ctx context.Context, req match.RunRequest) (match.Result, error)
}

// Errors returned by Run.
var (
	ErrDisabled = i18n.NewError("autopilot.err.disabled")
	ErrRunning  = i18n.NewError("autopilot.err.running")
)

// extractingTimeout is how long a job may sit in "extracting" before it is
// given up (its queue item was purged or the provider never answered).
const extractingTimeout = 24 * time.Hour

// readyTimeout is how long after its discovery a job may still be extracted and
// scored; later it is not "new" enough to bother the user with.
const readyTimeout = 7 * 24 * time.Hour

// maxDiscover bounds the jobs taken into the funnel by one run.
const maxDiscover = 500

// maxRerankAttempts is how often a job may fail its rerank before it is dropped.
const maxRerankAttempts = 2

// Runner drives the funnel. One run at a time.
type Runner struct {
	Store   *store.Store
	Profile func() (*profile.Profile, error)
	Extract Extractor
	Match   Matcher
	// Busy returns a non-empty reason while another fetch or match run is
	// active; the extraction/rerank phases wait for it to end.
	Busy func() string
	// Notify shows one notification (nil = notifications unavailable).
	Notify func(title, body string) error
	// Quiet reports the user's quiet hours; the notification waits for their
	// end (nil = none).
	Quiet func() bool
	// Emit reports the trigger of a finished run, after its log row is
	// committed (set by main to forward "autopilot:finished"; nil in tests).
	Emit func(trigger string)
	Now  func() time.Time

	mu           sync.Mutex
	running      bool
	notifyFailed time.Time
	// shown holds the announced jobs for which that could not be stored.
	shown map[int64]bool
	// While its provider refuses or cannot be reached, extraction or scoring
	// (they may use different ones) waits and then asks with one posting.
	pauses map[string]pause // by ClassExtract, ClassRerank
	// stoppedUntil: the user pressed Stop. Only time ends it.
	stoppedUntil time.Time
	// read counts extracted jobs; unread holds that count at a job's last
	// reading that failed at the provider: see givenUp.
	read   int
	unread map[int64]readFailure
	// ranked counts scored jobs, unscored holds that count at a job's last call
	// that failed at the provider: see afterRerank.
	ranked   int
	unscored map[int64]scoreFailure
	// heldBack: every job ready for scoring failed often while others were scored.
	heldBack bool
	// aheadSince: since when the autopilot seems switched on in the future.
	aheadSince time.Time
}

// pause ends at until and doubles with every failure in a row.
type pause struct {
	until    time.Time
	failures int
	revision int // of the provider settings; a change there ends the pause
}

// readFailure: first is r.read at the last failure, count the failures with an
// answer for others in between, total all of them.
type readFailure struct{ first, count, total int }

type scoreFailure struct {
	ranked, total int
	others        bool // others were scored in its batch, or since
	at            time.Time
}

// scoreRetry is how long a posting waits after maxFreeFailures failed scorings. Such calls
// are not counted, and alone in the queue it is never given up.
const scoreRetry = 2 * time.Hour

// maxFreeFailures is how many failed readings of one posting give their call back, and how
// many failed scorings are repeated at the pace of the provider pause.
const maxFreeFailures = 8

// switchedOnAhead reports that the autopilot was switched on while the
// computer's clock was ahead: it would find no job until that day. When jobs
// were seen "later than now" too, the clock may be the one that is wrong, just
// after a start with an empty battery; that is put right within the hour.
func (r *Runner) switchedOnAhead(ctx context.Context, cfg Settings) bool {
	now := r.Now()
	r.mu.Lock()
	if cfg.EnabledAt <= model.FormatTime(now) {
		r.aheadSince = time.Time{}
		r.mu.Unlock()
		return false
	}
	if r.aheadSince.IsZero() || now.Before(r.aheadSince) {
		r.aheadSince = now
	}
	waited := now.Sub(r.aheadSince) >= time.Hour
	r.mu.Unlock()
	if waited {
		return true
	}
	var later bool
	err := r.Store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM jobs WHERE first_seen_at > ?)`, model.FormatTime(now)).Scan(&later)
	return err == nil && !later
}

// Pauses after a provider failure.
const (
	minProviderPause = 5 * time.Minute
	maxProviderPause = 30 * time.Minute
)

// New builds a runner with the wall clock.
func New(st *store.Store, prof func() (*profile.Profile, error), ex Extractor, m Matcher) *Runner {
	return &Runner{Store: st, Profile: prof, Extract: ex, Match: m, Now: time.Now}
}

func (r *Runner) budget() *Budget { return &Budget{DB: r.Store.DB(), Now: r.Now} }

// RunReport is what one run did.
type RunReport struct {
	NewJobs      int      `json:"newJobs"`
	Plausible    int      `json:"plausible"`
	Skipped      int      `json:"skipped"`
	ExtractCalls int      `json:"extractCalls"`
	RerankCalls  int      `json:"rerankCalls"`
	Notified     int      `json:"notified"`
	Notes        []string `json:"notes"`
	Error        string   `json:"error"`
}

func (p RunReport) empty() bool {
	return p.NewJobs+p.ExtractCalls+p.RerankCalls+p.Notified == 0 && p.Error == ""
}

// Summary is the one-line description stored with the run, in the UI language
// at the time of the run (it is persisted as text, not re-rendered later).
func (p RunReport) Summary() string {
	var parts []string
	if p.NewJobs > 0 {
		parts = append(parts, i18n.LN("autopilot.summary.newJobs", p.NewJobs, p.NewJobs, p.Plausible, p.Skipped))
	}
	if p.ExtractCalls > 0 {
		parts = append(parts, i18n.LN("autopilot.summary.extract", p.ExtractCalls, p.ExtractCalls))
	}
	if p.RerankCalls > 0 {
		parts = append(parts, i18n.L("autopilot.summary.rerank", p.RerankCalls))
	}
	if p.Notified > 0 {
		parts = append(parts, i18n.LN("autopilot.summary.notified", p.Notified, p.Notified))
	}
	parts = append(parts, p.Notes...)
	return strings.Join(parts, " · ")
}

// Run advances the funnel as far as budgets and the busy state allow. It is
// idempotent and cheap when there is nothing to do, so it is called after
// every fetch, by the periodic tick and by "Şimdi çalıştır".
func (r *Runner) Run(ctx context.Context, trigger string) (RunReport, error) {
	cfg := LoadSettings(ctx, r.Store)
	var rep RunReport
	if !cfg.Enabled {
		return rep, ErrDisabled
	}
	if r.switchedOnAhead(ctx, cfg) {
		if err := cfg.startNow(ctx, r.Store, r.Now()); err != nil {
			return rep, err
		}
	}
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return rep, ErrRunning
	}
	r.running = true
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.running = false
		r.mu.Unlock()
		// Run returns after the log row is committed, so listeners can reload
		// what the run wrote. Runs that never started (ErrRunning/ErrDisabled
		// return above) do not emit; the active run emits when it ends.
		if r.Emit != nil {
			r.Emit(trigger)
		}
	}()

	if trigger == "manual" {
		r.mu.Lock()
		r.stoppedUntil = time.Time{} // the user may just have fixed the key
		for class, p := range r.pauses {
			r.pauses[class] = pause{failures: p.failures}
		}
		r.mu.Unlock()
	}
	started := r.Now()
	err := r.run(ctx, cfg, &rep)
	if err != nil && !errors.Is(err, context.Canceled) {
		rep.Error = err.Error()
	}
	if !rep.empty() || trigger == "manual" && len(rep.Notes) > 0 { // who pressed "Run now" is told why nothing came of it
		r.logRun(context.WithoutCancel(ctx), trigger, started, rep)
	}
	return rep, err
}

// Running reports whether a run is in progress.
func (r *Runner) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

func (r *Runner) run(ctx context.Context, cfg Settings, rep *RunReport) error {
	prof, err := r.Profile()
	if err != nil {
		return err
	}
	if prof.Empty() {
		rep.Notes = append(rep.Notes, i18n.L("autopilot.note.fillProfile"))
		return nil
	}
	// Copies the user merged since they entered the funnel: the kept posting
	// stands for them. When the merge is undone, discover takes them in again.
	if err := r.unpaid(ctx, `job_id IN (SELECT job_id FROM job_merges)`, store.QueueDone, store.QueuePending); err != nil {
		return err
	}
	if _, err := r.Store.DB().ExecContext(ctx, `DELETE FROM autopilot_jobs
		WHERE stage IN ('new','candidate','extracting','ready','ranked') AND (stage <> 'ranked' OR notified_at = '')
		AND job_id IN (SELECT job_id FROM job_merges)`); err != nil {
		return err
	}
	// Jobs looked at again come first and are not counted: the report is about new ones.
	if err := r.takeBack(ctx, cfg); err != nil {
		return err
	}
	if err := r.profileChanged(ctx, prof); err != nil {
		return err
	}
	if err := r.cheapFilter(ctx, prof, &RunReport{}); err != nil {
		return err
	}
	if err := r.discover(ctx, cfg, rep); err != nil {
		return err
	}
	if err := r.cheapFilter(ctx, prof, rep); err != nil {
		return err
	}
	if err := r.syncExtraction(ctx); err != nil {
		return err
	}
	if reason := r.busyReason(ctx); reason != "" {
		rep.Notes = append(rep.Notes, i18n.L("autopilot.note.retryLater", reason))
	} else {
		if err := r.extract(ctx, cfg, rep); err != nil {
			rep.Notes = append(rep.Notes, i18n.L("autopilot.note.extractFailed", err.Error()))
		}
		// What is set now counts: a run takes minutes.
		if cfg = LoadSettings(ctx, r.Store); !cfg.Enabled {
			return stopReading(ctx, r.Store, r.Now())
		}
		if err := r.rerank(ctx, cfg, prof, rep); err != nil {
			return err
		}
	}
	if cfg = LoadSettings(ctx, r.Store); !cfg.Enabled {
		return nil
	}
	return r.notify(ctx, cfg, rep)
}

// busyReason says why LLM work must wait, or "" when it may proceed.
func (r *Runner) busyReason(ctx context.Context) string {
	if r.Busy != nil {
		if s := r.Busy(); s != "" {
			return s
		}
	}
	pend, run, _, _, err := r.Store.QueueCounts(ctx, store.KindExtract)
	if err != nil {
		return ""
	}
	var ours int
	_ = r.Store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM autopilot_jobs a JOIN jobs j ON j.id = a.job_id
		WHERE a.stage = ? AND j.extraction_status = ?`, StageExtracting, model.ExtractionQueued).Scan(&ours)
	if pend+run > ours {
		return i18n.L("autopilot.busy.extractQueue")
	}
	return ""
}

func (r *Runner) setStage(ctx context.Context, id int64, stage, reason string, pre float64) error {
	_, err := r.Store.DB().ExecContext(ctx, `UPDATE autopilot_jobs SET stage = ?, reason = ?, pre = ?, updated_at = ?, profile_version = '' WHERE job_id = ?`,
		stage, reason, pre, model.FormatTime(r.Now()), id)
	return err
}

// skippedBy notes the profile that kept the job out of the funnel.
func (r *Runner) skippedBy(ctx context.Context, id int64, version string) error {
	_, err := r.Store.DB().ExecContext(ctx, `UPDATE autopilot_jobs SET profile_version = ? WHERE job_id = ?`, version, id)
	return err
}

// profileChanged takes the jobs of the last days that only an earlier profile kept out,
// or a field that has changed since (see store.rejudge), back into the funnel: the local filter looks at them again, for free.
func (r *Runner) profileChanged(ctx context.Context, prof *profile.Profile) error {
	_, err := r.Store.DB().ExecContext(ctx, `UPDATE autopilot_jobs SET stage = ?, reason = '', profile_version = '', updated_at = ? WHERE `+otherProfile,
		append([]any{StageNew, model.FormatTime(r.Now())}, r.otherProfileArgs(prof)...)...)
	return err
}

// otherProfile selects the jobs profileChanged takes back.
const otherProfile = `stage = 'skipped' AND notified_at = '' AND profile_version NOT IN ('', ?) AND discovered_at >= ?
	AND EXISTS (SELECT 1 FROM jobs j WHERE j.id = job_id AND j.closed = 0 AND j.user_state = '` + string(model.StateNew) + `') AND job_id NOT IN (SELECT job_id FROM job_merges)`

func (r *Runner) otherProfileArgs(prof *profile.Profile) []any {
	return []any{profile.MatchVersion(prof), model.FormatTime(r.Now().Add(-readyTimeout))}
}

// cameBack selects the jobs that left the funnel or missed their notice
// because they were closed, hidden or saved, and are open and new again: a
// board that answered with nothing or a part once, or a click taken back.
const cameBack = `(stage = 'skipped' AND reason IN (?, ?) OR notified_at = '` + goneNotified + `') AND discovered_at >= ?
	AND EXISTS (SELECT 1 FROM jobs j WHERE j.id = job_id AND j.closed = 0 AND j.user_state = '` + string(model.StateNew) + `') AND job_id NOT IN (SELECT job_id FROM job_merges)`

func (r *Runner) cameBackArgs() []any {
	return []any{i18n.T(i18n.TR, "autopilot.skip.notNew"), i18n.T(i18n.EN, "autopilot.skip.notNew"), model.FormatTime(r.Now().Add(-readyTimeout))}
}

// takeBack puts the jobs of cameBack into the funnel again.
func (r *Runner) takeBack(ctx context.Context, cfg Settings) error {
	if cfg.EnabledAt == "" {
		return nil
	}
	_, err := r.Store.DB().ExecContext(ctx, `UPDATE autopilot_jobs SET stage = CASE stage WHEN 'skipped' THEN 'new' ELSE stage END,
		reason = '', notified_at = '', updated_at = ? WHERE `+cameBack, append([]any{model.FormatTime(r.Now())}, r.cameBackArgs()...)...)
	return err
}

// discover takes jobs first seen since the autopilot was enabled, and not
// seen by it before, into the funnel.
func (r *Runner) discover(ctx context.Context, cfg Settings, rep *RunReport) error {
	if cfg.EnabledAt == "" {
		return nil
	}
	now := model.FormatTime(r.Now())
	res, err := r.Store.DB().ExecContext(ctx, `INSERT INTO autopilot_jobs(job_id, stage, discovered_at, updated_at)
		SELECT j.id, ?, ?, ? FROM jobs j WHERE j.closed = 0 AND j.user_state = '`+string(model.StateNew)+`' AND j.first_seen_at >= ?
		AND j.id NOT IN (SELECT job_id FROM job_merges)
		AND NOT EXISTS (SELECT 1 FROM autopilot_jobs a WHERE a.job_id = j.id)
		ORDER BY j.first_seen_at DESC, j.id DESC LIMIT ?`, StageNew, now, now, cfg.EnabledAt, maxDiscover)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	rep.NewJobs += int(n)
	return nil
}

func (r *Runner) idsAt(ctx context.Context, stage string) ([]int64, error) {
	rows, err := r.Store.DB().QueryContext(ctx, `SELECT job_id FROM autopilot_jobs WHERE stage = ? ORDER BY pre DESC, job_id`, stage)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// cheapFilter moves "new" jobs to candidate or skipped using only local
// information: still open and untriaged, hard filters on the board data
// (which includes the role category from the title heuristic and every
// preference), and the keyword prefilter.
func (r *Runner) cheapFilter(ctx context.Context, prof *profile.Profile, rep *RunReport) error {
	ids, err := r.idsAt(ctx, StageNew)
	if err != nil || len(ids) == 0 {
		return err
	}
	rows, err := r.Store.MatchRows(ctx, ids)
	if err != nil {
		return err
	}
	seen := map[int64]bool{}
	terms, fields := profileTerms(prof), match.TargetFields(prof) // a nurse's posting in another language shares no word
	for _, row := range rows {
		seen[row.Job.ID] = true
		j := row.Job
		stage, reason, pre, byProfile := StageCandidate, "", 0.0, false
		switch {
		case j.Closed || j.UserState != model.StateNew:
			stage, reason = StageSkipped, i18n.L("autopilot.skip.notNew")
		default:
			if f := match.HardFilters(prof, j, r.Now()); !f.Passed {
				stage, reason, byProfile = StageSkipped, firstFailure(f), true
			} else if score, ok := KeywordScore(terms, j); !ok && !fields[j.RoleCategory] {
				stage, reason, byProfile = StageSkipped, i18n.L("autopilot.skip.noKeyword"), true
			} else {
				pre = score
			}
		}
		if err := r.setStage(ctx, j.ID, stage, reason, pre); err != nil {
			return err
		}
		if byProfile {
			if err := r.skippedBy(ctx, j.ID, profile.MatchVersion(prof)); err != nil {
				return err
			}
		}
		if stage == StageCandidate {
			rep.Plausible++
		} else {
			rep.Skipped++
		}
	}
	for _, id := range ids { // job vanished
		if !seen[id] {
			_ = r.setStage(ctx, id, StageSkipped, i18n.L("autopilot.skip.deleted"), 0)
		}
	}
	return nil
}

// syncExtraction moves "extracting" jobs on according to their extraction
// status, which the pipeline workers maintain (also across restarts).
func (r *Runner) syncExtraction(ctx context.Context) error {
	if err := r.unpaid(ctx, `job_id > 0`, store.QueueDone); err != nil {
		return err
	}
	rows, err := r.Store.DB().QueryContext(ctx, `SELECT a.job_id, a.updated_at, j.extraction_status FROM autopilot_jobs a
		JOIN jobs j ON j.id = a.job_id WHERE a.stage = ?`, StageExtracting)
	if err != nil {
		return err
	}
	type item struct {
		id             int64
		updated, state string
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.updated, &it.state); err != nil {
			rows.Close()
			return err
		}
		items = append(items, it)
	}
	rows.Close()
	failed, answered := false, 0
	for _, it := range items {
		if it.state == model.ExtractionDone {
			answered++
		}
	}
	r.read += answered
	for _, it := range items {
		switch it.state {
		case model.ExtractionDone:
			delete(r.unread, it.id)
			err = r.setStage(ctx, it.id, StageReady, "", r.preOf(ctx, it.id))
		case model.ExtractionFailed:
			code := r.Store.ExtractionProviderFailed(ctx, it.id)
			if code == 0 {
				err = r.setStage(ctx, it.id, StageSkipped, i18n.L("autopilot.skip.extractFailed"), 0)
				break
			}
			// The posting was not judged: give the call back and ask again later.
			failed = true
			if r.givenUp(it.id) {
				err = r.setStage(ctx, it.id, StageSkipped, i18n.L("autopilot.skip.extractFailed"), 0)
				break
			}
			// A posting that keeps failing uses the daily limit: alone in the queue it
			// is never given up, and nothing else would stop the calls.
			if t := model.ParseTime(it.updated); !t.IsZero() && r.unread[it.id].total <= maxFreeFailures {
				_ = r.budget().Release(ctx, Reservation{Class: ClassExtract, Day: DayKey(t.In(r.Now().Location())), Granted: 1}, 1)
			}
			err = r.setStage(ctx, it.id, StageCandidate, "", r.preOf(ctx, it.id))
		case model.ExtractionNone:
			err = r.setStage(ctx, it.id, StageCandidate, "", r.preOf(ctx, it.id)) // queue entry was purged: ask again
		default:
			if t := model.ParseTime(it.updated); !t.IsZero() && r.Now().Sub(t) > extractingTimeout && !r.queued(ctx, store.QueueKey(store.KindExtract, it.id)) {
				err = r.setStage(ctx, it.id, StageSkipped, i18n.L("autopilot.skip.extractTimeout"), 0)
			}
		}
		if err != nil {
			return err
		}
	}
	r.noteProvider(ClassExtract, r.revision(), answered > 0, failed)
	return nil
}

// unpaid gives the daily limit back for jobs being read, matching where, that the pipeline
// dropped without a call, or will: the user hid or merged them while they waited. Only
// for items the autopilot queued itself; others never counted.
func (r *Runner) unpaid(ctx context.Context, where string, states ...string) error {
	for _, state := range states {
		rows, err := r.Store.DB().QueryContext(ctx, `SELECT a.updated_at FROM autopilot_jobs a JOIN jobs j ON j.id = a.job_id
			JOIN job_queue q ON q.key = '`+store.KindExtract+`:' || a.job_id AND q.kind = '`+store.KindExtract+`'
			WHERE a.stage = ? AND q.state = ? AND q.priority = ? AND (q.state = '`+store.QueuePending+`' OR j.extraction_status = ? OR j.extracted_at < a.updated_at) AND a.`+where,
			StageExtracting, state, store.PriorityAutopilot, model.ExtractionNone)
		if err != nil {
			return err
		}
		var days []string
		for rows.Next() {
			var at string
			if err := rows.Scan(&at); err != nil {
				rows.Close()
				return err
			}
			days = append(days, at)
		}
		rows.Close()
		for _, at := range days {
			if t := model.ParseTime(at); !t.IsZero() {
				_ = r.budget().Release(ctx, Reservation{Class: ClassExtract, Day: DayKey(t.In(r.Now().Location())), Granted: 1}, 1)
			}
		}
	}
	return nil
}

// givenUp reports whether the readings of a job keep failing while the provider
// answers for others: then it is the posting's fault. Each failure that counts
// needs an answer since the one before, as an outage fails all of them.
func (r *Runner) givenUp(id int64) bool {
	f, tried := r.unread[id]
	if !tried {
		if r.unread == nil {
			r.unread = map[int64]readFailure{}
		}
	} else if r.read > f.first {
		f.count++
	}
	f.first = r.read
	f.total++
	r.unread[id] = f
	return f.count >= maxRerankAttempts
}

// revision changes with every change of a provider, a key or a route.
func (r *Runner) revision() int {
	if m, ok := r.Match.(interface{ Revision() int }); ok {
		return m.Revision()
	}
	return 0
}

// noteProvider ends the pause after an answer and starts a longer one after a
// provider failure. revision is that of the settings the calls were made with.
func (r *Runner) noteProvider(class string, revision int, answered, failed bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pauses == nil {
		r.pauses = map[string]pause{}
	}
	switch p := r.pauses[class]; {
	case answered:
		delete(r.pauses, class)
	case failed:
		if p.revision != revision {
			p.failures = 0
		}
		r.pauses[class] = pause{r.Now().Add(min(minProviderPause<<min(p.failures, 10), maxProviderPause)), p.failures + 1, revision}
	}
}

// providerPause returns the end of the current pause of a class (zero = none)
// and how often in a row its provider has failed.
func (r *Runner) providerPause(class string) (until time.Time, failures int) {
	now := r.revision()
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.pauses[class]
	if p.revision != now { // the user put something right in Settings
		p = pause{}
	}
	if until = p.until; until.Before(r.stoppedUntil) {
		until = r.stoppedUntil
	}
	if !r.Now().Before(until) {
		until = time.Time{}
	}
	return until, p.failures
}

// queued reports whether a queue entry still waits or runs (the app may have
// been closed since it was made).
func (r *Runner) queued(ctx context.Context, key string) bool {
	active, err := r.Store.QueueActive(ctx, key)
	return err == nil && active
}

func (r *Runner) preOf(ctx context.Context, id int64) float64 {
	var pre float64
	_ = r.Store.DB().QueryRowContext(ctx, `SELECT pre FROM autopilot_jobs WHERE job_id = ?`, id).Scan(&pre)
	return pre
}

// extract queues extraction for candidates, best keyword score first, within
// today's extraction budget. Already extracted candidates move on for free.
func (r *Runner) extract(ctx context.Context, cfg Settings, rep *RunReport) error {
	// Only the states are read: more postings can wait for the daily budget than
	// it ever covers, and this runs every tick.
	rows, err := r.Store.DB().QueryContext(ctx, `SELECT a.job_id, a.pre, j.closed, j.user_state, j.extraction_status, j.extraction_provider_failed, a.discovered_at, `+hasText+`
		FROM autopilot_jobs a JOIN jobs j ON j.id = a.job_id WHERE a.stage = ? ORDER BY a.pre DESC, a.job_id`, StageCandidate)
	if err != nil {
		return err
	}
	type item struct {
		id            int64
		pre           float64
		closed, fault int
		state, status string
		found         string
		text          bool
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.pre, &it.closed, &it.state, &it.status, &it.fault, &it.found, &it.text); err != nil {
			rows.Close()
			return err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var need []int64
	for _, it := range items {
		switch {
		case it.closed == 1 || it.state != string(model.StateNew):
			err = r.setStage(ctx, it.id, StageSkipped, i18n.L("autopilot.skip.notNew"), it.pre)
		case it.status == model.ExtractionDone:
			err = r.setStage(ctx, it.id, StageReady, "", it.pre)
		case it.status == model.ExtractionQueued:
			err = r.setStage(ctx, it.id, StageExtracting, "", it.pre) // someone else's call, not ours to count
		case it.status == model.ExtractionFailed && it.fault == 0:
			err = r.setStage(ctx, it.id, StageSkipped, i18n.L("autopilot.skip.extractFailed"), it.pre)
		case r.tooOld(it.found): // rerank would drop it, after the call was paid
			err = r.setStage(ctx, it.id, StageSkipped, i18n.L("autopilot.skip.waitedTooLong"), it.pre)
		case it.text:
			need = append(need, it.id) // ordered by pre desc
		}
		if err != nil {
			return err
		}
	}
	if len(need) == 0 {
		return nil
	}
	until, failures := r.providerPause(ClassExtract)
	if !until.IsZero() {
		return nil
	}
	used, err := r.budget().Used(ctx, ClassExtract, r.Now())
	if err != nil {
		return err
	}
	room := cfg.MaxExtractPerDay - used
	if failures > 0 {
		// Another posting each time: the best one may be what makes it fail.
		i := failures % len(need)
		need, room = append(need[i:len(need):len(need)], need[:i]...), min(room, 1)
	}
	if need, err = r.withText(ctx, need, room); err != nil || len(need) == 0 {
		return err
	}
	res, err := r.budget().Reserve(ctx, ClassExtract, len(need), cfg.MaxExtractPerDay)
	if err != nil {
		return err
	}
	if res.Granted == 0 {
		return nil
	}
	batch := need[:res.Granted]
	queued, err := r.Extract.EnqueueExtraction(ctx, batch, false, store.PriorityAutopilot)
	_ = r.budget().Release(context.WithoutCancel(ctx), res, res.Granted-queued)
	rep.ExtractCalls += queued
	if err != nil && queued == 0 {
		return err
	}
	for _, id := range batch {
		if e := r.setStage(ctx, id, StageExtracting, "", r.preOf(ctx, id)); e != nil {
			return e
		}
	}
	return nil
}

// hasText tells the postings that can be read, by the size alone: reading the texts of all
// that wait would be too much for every tick. withText looks at those that are taken.
const hasText = `octet_length(j.description_text) >= 20`

// withText returns the first n of the jobs that have a text to read. The others, of an alert
// mail or a detail page that failed, wait for a fetch that brings one: the pipeline would
// refuse them for good, and each would use one of the day's calls.
func (r *Runner) withText(ctx context.Context, ids []int64, n int) ([]int64, error) {
	var out []int64
	for _, id := range ids {
		if len(out) >= n {
			break
		}
		var text string
		if err := r.Store.DB().QueryRowContext(ctx, `SELECT description_text FROM jobs WHERE id = ?`, id).Scan(&text); err != nil {
			return nil, err
		}
		if contract.HasPostingText(text) {
			out = append(out, id)
		}
	}
	return out, nil
}

// rerank runs the hard filters again on the extracted data, then sends the
// best K ready jobs (by keyword score recomputed with the extracted skills)
// to the LLM rerank, within today's rerank budget.
func (r *Runner) rerank(ctx context.Context, cfg Settings, prof *profile.Profile, rep *RunReport) error {
	ids, err := r.idsAt(ctx, StageReady)
	if err != nil || len(ids) == 0 {
		return err
	}
	rows, err := r.Store.MatchRows(ctx, ids)
	if err != nil {
		return err
	}
	terms, fields := profileTerms(prof), match.TargetFields(prof) // a nurse's posting in another language shares no word
	pv := profile.MatchVersion(prof)
	var elig []scored
	held := true
	for _, row := range rows {
		j := row.Job
		var stage, reason string
		byProfile := false
		switch {
		case j.Closed || j.UserState != model.StateNew:
			stage, reason = StageSkipped, i18n.L("autopilot.skip.notNew")
		case r.scored(ctx, j.ID, pv) && match.HardFilters(prof, j, r.Now()).Passed:
			// The next start finished what quitting had left open: it is paid for
			// and needs no budget to be announced.
			if err := r.setStage(ctx, j.ID, StageRanked, "", r.preOf(ctx, j.ID)); err != nil {
				return err
			}
			continue
		case r.stale(ctx, j.ID):
			stage, reason = StageSkipped, i18n.L("autopilot.skip.waitedTooLong")
		default:
			if f := match.HardFilters(prof, j, r.Now()); !f.Passed {
				stage, reason, byProfile = StageSkipped, firstFailure(f), true
			} else if score, ok := KeywordScore(terms, j); !ok && !fields[j.RoleCategory] {
				stage, reason, byProfile = StageSkipped, i18n.L("autopilot.skip.noKeyword"), true
			} else {
				f := r.unscored[j.ID]
				held = held && f.total >= maxFreeFailures && f.others
				if f.total < maxFreeFailures || r.Now().Sub(f.at) >= scoreRetry {
					elig = append(elig, scored{j.ID, score})
				}
			}
		}
		if stage != "" {
			if err := r.setStage(ctx, j.ID, stage, reason, 0); err != nil {
				return err
			}
			if byProfile {
				if err := r.skippedBy(ctx, j.ID, profile.MatchVersion(prof)); err != nil {
					return err
				}
			}
			rep.Skipped++
		}
	}
	r.mu.Lock()
	r.heldBack = held
	r.mu.Unlock()
	if len(elig) == 0 {
		return nil
	}
	sortByPre(elig)
	until, failures := r.providerPause(ClassRerank)
	if !until.IsZero() {
		return nil
	}
	if failures > 0 {
		i := failures % len(elig)
		elig = elig[i : i+1]
	}
	res, err := r.budget().Reserve(ctx, ClassRerank, min(cfg.RerankTopK, len(elig)), cfg.MaxRerankPerDay)
	if err != nil || res.Granted == 0 {
		return err
	}
	batch := make([]int64, res.Granted)
	for i := range batch {
		batch[i] = elig[i].id
	}
	rev := r.revision()
	mres, merr := r.Match.RunExclusive(ctx, match.RunRequest{IDs: batch, Limit: len(batch)})
	spent := mres.Ranked + mres.Failed - mres.Unjudged // a refused call costs nothing
	r.noteProvider(ClassRerank, rev, mres.Ranked > 0, mres.Aborted || mres.Unjudged > 0)
	if errors.Is(merr, context.Canceled) {
		// Quitting leaves the open reranks in the queue; the next start runs them.
		for _, id := range batch {
			if r.queued(context.WithoutCancel(ctx), store.QueueKey(store.KindRerank, id)) {
				spent++
			}
		}
		spent = min(spent, res.Granted)
		mres.Aborted = true // the rest of the batch was not judged
		if ctx.Err() == nil {
			// The user pressed Stop: the next tick must not start over.
			r.mu.Lock()
			r.stoppedUntil = r.Now().Add(maxProviderPause)
			r.mu.Unlock()
		}
	}
	_ = r.budget().Release(context.WithoutCancel(ctx), res, res.Granted-spent)
	rep.RerankCalls += spent
	if errors.Is(merr, match.ErrBusy) {
		return nil
	}
	bg := context.WithoutCancel(ctx)
	r.ranked += mres.Ranked
	for _, id := range batch {
		if err := r.afterRerank(bg, id, profile.MatchVersion(prof), mres); err != nil {
			return err
		}
	}
	if merr != nil {
		return merr
	}
	return nil
}

// scored reports whether the job has a score for this version of the profile.
func (r *Runner) scored(ctx context.Context, id int64, pv string) bool {
	var status, with string
	err := r.Store.DB().QueryRowContext(ctx, `SELECT match_status, match_profile FROM jobs WHERE id = ?`, id).Scan(&status, &with)
	return err == nil && status == model.MatchRanked && with == pv
}

// stale reports whether a ready job has waited longer than readyTimeout.
func (r *Runner) stale(ctx context.Context, id int64) bool {
	var at string
	_ = r.Store.DB().QueryRowContext(ctx, `SELECT discovered_at FROM autopilot_jobs WHERE job_id = ?`, id).Scan(&at)
	return r.tooOld(at)
}

// tooOld reports whether a job discovered at the given time is not worth scoring any more.
func (r *Runner) tooOld(at string) bool {
	t := model.ParseTime(at)
	return !t.IsZero() && r.Now().Sub(t) > readyTimeout
}

// afterRerank records the outcome of one job of the rerank batch.
func (r *Runner) afterRerank(ctx context.Context, id int64, pv string, res match.Result) error {
	var status, scoredWith string
	err := r.Store.DB().QueryRowContext(ctx, `SELECT match_status, match_profile FROM jobs WHERE id = ?`, id).Scan(&status, &scoredWith)
	if errors.Is(err, sql.ErrNoRows) {
		return r.setStage(ctx, id, StageSkipped, i18n.L("autopilot.skip.deleted"), 0)
	}
	if err != nil {
		return err
	}
	if status == model.MatchRanked && scoredWith != pv && (res.Failed > 0 || res.Aborted || res.Ranked == 0) {
		status = "" // the call failed and the score of an older profile stayed
	}
	if status == model.MatchFilteredOut && scoredWith != pv {
		status = "" // an older profile excluded it, this run did not get to it
	}
	switch status {
	case model.MatchRanked:
		delete(r.unscored, id)
		return r.setStage(ctx, id, StageRanked, "", r.preOf(ctx, id))
	case model.MatchFilteredOut:
		if err := r.setStage(ctx, id, StageSkipped, i18n.L("autopilot.reason.filter"), 0); err != nil {
			return err
		}
		return r.skippedBy(ctx, id, pv)
	}
	if !res.Aborted && res.Unjudged > 0 && res.Failed == 1 {
		// A call that fails while others work is the posting's fault after all. Each
		// failure that counts needs an answer since the one before, as in givenUp: an
		// outage that began at the last job of a batch would take that job else.
		last, tried := r.unscored[id]
		if r.unscored == nil {
			r.unscored = map[int64]scoreFailure{}
		}
		r.unscored[id] = scoreFailure{r.ranked, last.total + 1, last.others || res.Ranked > 0 || tried && r.ranked > last.ranked, r.Now()}
		if !tried || r.ranked == last.ranked {
			return nil
		}
	} else if res.Aborted || res.Unjudged > 0 || res.Ranked == 0 && res.Failed == 0 {
		return nil // the job was not judged (no provider, rejected key, cancelled): try again later
	}
	var attempts int
	_, err = r.Store.DB().ExecContext(ctx, `UPDATE autopilot_jobs SET attempts = attempts + 1 WHERE job_id = ?`, id)
	if err != nil {
		return err
	}
	_ = r.Store.DB().QueryRowContext(ctx, `SELECT attempts FROM autopilot_jobs WHERE job_id = ?`, id).Scan(&attempts)
	if attempts >= maxRerankAttempts {
		return r.setStage(ctx, id, StageSkipped, i18n.L("autopilot.skip.rerankFailed"), 0)
	}
	return nil
}

// notified marker for jobs that must never be announced (below the threshold,
// no longer new, notifications off).
const notNotified = "-"

// goneNotified marks a good job that was closed when its notice was due.
const goneNotified = "closed"

// notify announces ranked jobs above the user's score threshold, once. The
// jobs are marked only after the notification was shown, so a failed send is
// retried; a successful one is never repeated, across restarts too.
func (r *Runner) notify(ctx context.Context, cfg Settings, rep *RunReport) error {
	threshold := match.LoadSettings(ctx, r.Store).Threshold
	rows, err := r.Store.DB().QueryContext(ctx, `SELECT a.job_id, j.title, j.company, j.match_score, j.user_state, j.closed, j.match_status, j.first_seen_at, `+
		strings.ReplaceAll(effectiveDeadline, "jobs.", "j.")+`
		FROM autopilot_jobs a JOIN jobs j ON j.id = a.job_id
		WHERE a.stage = ? AND a.notified_at = '' AND a.job_id NOT IN (SELECT job_id FROM job_merges) ORDER BY j.match_score DESC, a.job_id`, StageRanked)
	if err != nil {
		return err
	}
	type cand struct {
		id             int64
		title, company string
		score          float64
	}
	var good []cand
	var dead, gone, unmarked []int64
	now := r.Now()
	since := model.FormatTime(now.Add(-matchWindow))
	for rows.Next() {
		var c cand
		var state, status, seen, deadline string
		var closed int
		if err := rows.Scan(&c.id, &c.title, &c.company, &c.score, &state, &closed, &status, &seen, &deadline); err != nil {
			rows.Close()
			return err
		}
		switch {
		case r.shown[c.id]:
			unmarked = append(unmarked, c.id)
		case status != model.MatchRanked || int(c.score+0.5) < threshold || state != string(model.StateNew):
			dead = append(dead, c.id)
		case closed == 1:
			gone = append(gone, c.id)
		case tooLate(deadline, now) || seen < since: // held back until "Bugün" no longer has it
			dead = append(dead, c.id)
		default:
			good = append(good, c)
		}
	}
	rows.Close()
	// The profile may have changed since the score: what it excludes now is no match. An old
	// score alone is no reason to say nothing.
	if prof, err := r.Profile(); err == nil && !prof.Empty() && len(good) > 0 {
		var ids []int64
		for _, c := range good {
			ids = append(ids, c.id)
		}
		jobs, err := r.Store.MatchRows(ctx, ids)
		if err != nil {
			return err
		}
		for _, row := range jobs {
			if !row.Forced && !match.HardFilters(prof, row.Job, now).Passed {
				dead = append(dead, row.Job.ID)
				good = slices.DeleteFunc(good, func(c cand) bool { return c.id == row.Job.ID })
			}
		}
	}
	mark := func(id int64, v string) error {
		_, err := r.Store.DB().ExecContext(ctx, `UPDATE autopilot_jobs SET notified_at = ? WHERE job_id = ? AND notified_at = ''`, v, id)
		return err
	}
	for _, id := range unmarked { // shown before, but the disk was full
		if err := mark(id, model.FormatTime(now)); err != nil {
			slog.Warn("autopilot notification not recorded", "err", err)
			break
		}
		delete(r.shown, id)
	}
	for _, id := range dead {
		if err := mark(id, notNotified); err != nil {
			return err
		}
	}
	for _, id := range gone {
		if err := mark(id, goneNotified); err != nil {
			return err
		}
	}
	if len(good) == 0 {
		return nil
	}
	if !cfg.Notify || r.Notify == nil {
		for _, c := range good {
			if err := mark(c.id, notNotified); err != nil {
				return err
			}
		}
		return nil
	}
	if r.Quiet != nil && r.Quiet() {
		return nil
	}
	if !r.notifyFailed.IsZero() && r.Now().Sub(r.notifyFailed) < 10*time.Minute {
		return nil
	}
	title := i18n.LN("autopilot.notify.title", len(good), len(good))
	var lines []string
	for i, c := range good {
		if i == 3 {
			lines = append(lines, i18n.L("autopilot.notify.more", len(good)-3))
			break
		}
		lines = append(lines, fmt.Sprintf("%s · %s (%d)", c.company, c.title, int(c.score+0.5)))
	}
	if err := r.Notify(title, strings.Join(lines, "\n")); err != nil {
		r.notifyFailed = r.Now()
		slog.Warn("autopilot notification", "err", err)
		return nil
	}
	r.notifyFailed = time.Time{}
	if r.shown == nil {
		r.shown = map[int64]bool{}
	}
	for _, c := range good {
		r.shown[c.id] = true
	}
	at := model.FormatTime(r.Now())
	for _, c := range good {
		if err := mark(c.id, at); err != nil {
			return err
		}
		delete(r.shown, c.id)
	}
	rep.Notified += len(good)
	return nil
}

func (r *Runner) logRun(ctx context.Context, trigger string, started time.Time, rep RunReport) {
	_, err := r.Store.DB().ExecContext(ctx, `INSERT INTO autopilot_runs(started_at, finished_at, trigger, new_jobs, plausible, skipped,
		extract_calls, rerank_calls, notified, summary, error) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		model.FormatTime(started), model.FormatTime(r.Now()), trigger, rep.NewJobs, rep.Plausible, rep.Skipped,
		rep.ExtractCalls, rep.RerankCalls, rep.Notified, rep.Summary(), rep.Error)
	if err != nil {
		slog.Warn("autopilot run log", "err", err)
	}
}

// HasWork reports whether a run could make progress: unfinished funnel stages,
// ranked jobs still to announce, new jobs not yet taken in, or jobs that came back.
func (r *Runner) HasWork(ctx context.Context) bool {
	cfg := LoadSettings(ctx, r.Store)
	if !cfg.Enabled {
		return false
	}
	if r.switchedOnAhead(ctx, cfg) {
		return true // a run puts it right
	}
	var n int
	_ = r.Store.DB().QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM autopilot_jobs WHERE stage IN ('new','candidate','extracting','ready') OR (stage = 'ranked' AND notified_at = ''))
		+ (SELECT COUNT(*) FROM jobs j WHERE ? <> '' AND j.closed = 0 AND j.user_state = '`+string(model.StateNew)+`' AND j.first_seen_at >= ?
		   AND j.id NOT IN (SELECT job_id FROM job_merges)
		   AND NOT EXISTS (SELECT 1 FROM autopilot_jobs a WHERE a.job_id = j.id))
		+ (SELECT COUNT(*) FROM autopilot_jobs WHERE `+cameBack+`)`, append([]any{cfg.EnabledAt, cfg.EnabledAt}, r.cameBackArgs()...)...).Scan(&n)
	if n > 0 {
		return true
	}
	if prof, err := r.Profile(); err == nil && !prof.Empty() {
		_ = r.Store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM autopilot_jobs WHERE `+otherProfile, r.otherProfileArgs(prof)...).Scan(&n)
	}
	return n > 0
}

// Loop runs the funnel periodically while there is work, so extraction that
// finished in the background is picked up and a restart resumes. It returns
// when ctx is cancelled.
func (r *Runner) Loop(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if r.HasWork(ctx) {
				if _, err := r.Run(ctx, "tick"); err != nil && !errors.Is(err, ErrRunning) && !errors.Is(err, ErrDisabled) && !errors.Is(err, context.Canceled) {
					slog.Warn("autopilot run", "err", err)
				}
			}
		}
	}
}
