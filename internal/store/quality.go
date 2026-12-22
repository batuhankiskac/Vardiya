package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/quality"
)

// qualityDescLimit bounds the description text loaded per job for the scan.
const qualityDescLimit = 6000

// QualityJobs loads every visible (not merged away) job in the shape the
// quality rules need. A job whose merged copy is online has no board to be
// missing from.
func (s *Store) QualityJobs(ctx context.Context) ([]quality.Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.source, j.title, j.company, j.company_slug, j.city,
		j.url, j.apply_url, substr(j.description_text, 1, ?), j.posted_at, j.last_seen_at, j.closed,
		CASE WHEN EXISTS (SELECT 1 FROM job_merges m JOIN job_sources s ON s.job_id = m.job_id WHERE m.into_id = j.id AND s.active = 1)
			THEN '' ELSE COALESCE(c.last_success_at, '') END
		FROM jobs j LEFT JOIN companies c ON c.slug = j.company_slug
		WHERE j.id NOT IN (SELECT job_id FROM job_merges)`, qualityDescLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []quality.Job
	for rows.Next() {
		var j quality.Job
		var closed int
		if err := rows.Scan(&j.ID, &j.Source, &j.Title, &j.Company, &j.CompanySlug, &j.City,
			&j.URL, &j.ApplyURL, &j.Description, &j.PostedAt, &j.LastSeenAt, &closed, &j.CompanyLastSuccess); err != nil {
			return nil, err
		}
		j.Closed = closed == 1
		out = append(out, j)
	}
	return out, rows.Err()
}

// ReplaceFlags swaps the whole job_flags table for the given result in one
// transaction, so readers never see a half-written scan.
func (s *Store) ReplaceFlags(ctx context.Context, flags map[int64][]model.JobFlag) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM job_flags`); err != nil {
		return err
	}
	st, err := tx.PrepareContext(ctx, `INSERT INTO job_flags(job_id, code, detail, ref) VALUES (?,?,?,?)
		ON CONFLICT(job_id, code) DO NOTHING`)
	if err != nil {
		return err
	}
	defer st.Close()
	for id, fs := range flags {
		for _, f := range fs {
			if _, err := st.ExecContext(ctx, id, f.Code, f.Detail, f.Ref); err != nil {
				// A job deleted during the scan violates the foreign key; skip it.
				continue
			}
		}
	}
	return tx.Commit()
}

// CloseOldStaleJobs marks as closed the jobs that are old, stale and
// untouched by the user. Only rows whose posted_at is known and older than
// quality.StaleAfter qualify: jobs merely missing from a board scan (posted
// recently or with an unknown date) stay open. Saved/tracked/applied rows are
// left alone. Returns the number of jobs newly closed.
func (s *Store) CloseOldStaleJobs(ctx context.Context, now time.Time) (int, error) {
	return s.closeOldStaleJobs(ctx, now, nil)
}

type staleCandidate struct {
	id       int64
	postedAt string
}

// closeOldStaleJobs selects candidates with a Go timestamp parse and then
// re-checks every mutable condition (state, closed, flag, posted_at, tracking,
// application) inside the guarded UPDATE. between, when set, runs between the
// two phases so tests can reproduce a concurrent user save.
func (s *Store) closeOldStaleJobs(ctx context.Context, now time.Time, between func() error) (int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.posted_at
		FROM jobs j
		JOIN job_flags f ON f.job_id = j.id AND f.code = ?
		WHERE j.user_state = 'new' AND j.closed = 0 AND j.posted_at <> ''
			AND NOT EXISTS (SELECT 1 FROM job_tracking t WHERE t.job_id = j.id)
			AND NOT EXISTS (SELECT 1 FROM applications a WHERE a.job_id = j.id)`, quality.CodeStale)
	if err != nil {
		return 0, err
	}
	var candidates []staleCandidate
	for rows.Next() {
		var c staleCandidate
		if err := rows.Scan(&c.id, &c.postedAt); err != nil {
			rows.Close()
			return 0, err
		}
		if p := model.ParseTime(c.postedAt); !p.IsZero() && now.Sub(p) > quality.StaleAfter {
			candidates = append(candidates, c)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if between != nil {
		if err := between(); err != nil {
			return 0, err
		}
	}
	if len(candidates) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `UPDATE jobs SET closed = 1
		WHERE id = ? AND user_state = 'new' AND closed = 0 AND posted_at = ?
			AND EXISTS (SELECT 1 FROM job_flags WHERE job_id = ? AND code = ?)
			AND NOT EXISTS (SELECT 1 FROM job_tracking WHERE job_id = ?)
			AND NOT EXISTS (SELECT 1 FROM applications WHERE job_id = ?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	closed := 0
	for _, c := range candidates {
		res, err := stmt.ExecContext(ctx, c.id, c.postedAt, c.id, quality.CodeStale, c.id, c.id)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			closed++
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return closed, nil
}

// JobFlags returns the stored flags of one job.
func (s *Store) JobFlags(ctx context.Context, id int64) ([]model.JobFlag, error) {
	return queryJobFlags(ctx, s.db, id)
}

// queryJobFlags is JobFlags on an arbitrary querier, so callers that hold a
// transaction can read the flags inside it.
func queryJobFlags(ctx context.Context, q querier, id int64) ([]model.JobFlag, error) {
	rows, err := q.QueryContext(ctx, `SELECT code, detail, ref FROM job_flags WHERE job_id = ? ORDER BY code`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.JobFlag{}
	for rows.Next() {
		var f model.JobFlag
		if err := rows.Scan(&f.Code, &f.Detail, &f.Ref); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// DuplicateRow is a job shown in the "other sources" list of the detail pane.
type DuplicateRow struct {
	ID        int64           `json:"id"`
	Title     string          `json:"title"`
	Company   string          `json:"company"`
	Source    model.ATS       `json:"source"`
	URL       string          `json:"url"`
	UserState model.UserState `json:"userState"`
}

// DuplicateInfo lists the other jobs of the same duplicate group and the
// jobs the user already merged into this one.
type DuplicateInfo struct {
	Others []DuplicateRow `json:"others"`
	Merged []DuplicateRow `json:"merged"`
}

func (s *Store) dupRows(ctx context.Context, query string, args ...any) ([]DuplicateRow, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DuplicateRow{}
	for rows.Next() {
		var r DuplicateRow
		var src, state string
		if err := rows.Scan(&r.ID, &r.Title, &r.Company, &src, &r.URL, &state); err != nil {
			return nil, err
		}
		r.Source, r.UserState = model.ATS(src), model.UserState(state)
		out = append(out, r)
	}
	return out, rows.Err()
}

// Duplicates returns the likely duplicates of a job and its merged rows.
func (s *Store) Duplicates(ctx context.Context, id int64) (DuplicateInfo, error) {
	var info DuplicateInfo
	var ref int64
	err := s.db.QueryRowContext(ctx, `SELECT ref FROM job_flags WHERE job_id = ? AND code = 'duplicate'`, id).Scan(&ref)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return info, err
	}
	info.Others = []DuplicateRow{}
	if ref != 0 {
		info.Others, err = s.dupRows(ctx, `SELECT j.id, j.title, j.company, j.source, j.url, j.user_state
			FROM jobs j JOIN job_flags f ON f.job_id = j.id AND f.code = 'duplicate'
			WHERE f.ref = ? AND j.id <> ? AND j.id NOT IN (SELECT job_id FROM job_merges)
			ORDER BY j.id`, ref, id)
		if err != nil {
			return info, err
		}
	}
	info.Merged, err = s.dupRows(ctx, `SELECT j.id, j.title, j.company, j.source, j.url, j.user_state
		FROM jobs j JOIN job_merges m ON m.job_id = j.id WHERE m.into_id = ? ORDER BY j.id`, id)
	return info, err
}

// MergeJobs hides dupID and shows its postings on intoID. A duplicate that
// already carries tracking or an application package is refused: merging it
// away would hide work the user did.
func (s *Store) MergeJobs(ctx context.Context, dupID, intoID int64, now string) error {
	if dupID == intoID {
		return i18n.NewError("store.aJobCannotBeMerged")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var state string
	if err := tx.QueryRowContext(ctx, `SELECT user_state FROM jobs WHERE id = ?`, dupID).Scan(&state); err != nil {
		return ErrNotFound
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE id = ?`, intoID).Scan(&n); err != nil || n == 0 {
		return ErrNotFound
	}
	switch model.UserState(state) {
	case model.StateNew, model.StateSaved, model.StateHidden:
	default:
		return i18n.NewError("store.thisJobIsTrackedIt", i18n.L("state."+state))
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM applications WHERE job_id = ?`, dupID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return i18n.NewError("store.thisJobHasAnApplication")
	}
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM jobs WHERE id = ? AND TRIM(COALESCE(notes, '')) <> '')
		+ (SELECT COUNT(*) FROM job_tracking WHERE job_id = ? AND next_action || next_action_at || contact || deadline_at <> '')`, dupID, dupID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return i18n.NewError("store.thisJobHasNotes")
	}
	// The target may itself be merged away: follow it to the kept row.
	var target int64
	if err := tx.QueryRowContext(ctx, `SELECT into_id FROM job_merges WHERE job_id = ?`, intoID).Scan(&target); err == nil {
		intoID = target
	}
	if dupID == intoID {
		return i18n.NewError("store.theseJobsAreAlreadyMerged")
	}
	// Whatever was merged into the duplicate follows it.
	if _, err := tx.ExecContext(ctx, `UPDATE job_merges SET into_id = ? WHERE into_id = ?`, intoID, dupID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO job_merges(job_id, into_id, merged_at) VALUES (?,?,?)
		ON CONFLICT(job_id) DO UPDATE SET into_id = excluded.into_id, merged_at = excluded.merged_at`, dupID, intoID, now); err != nil {
		return err
	}
	// Interview preparation goes along unless the other job has its own.
	if _, err := tx.ExecContext(ctx, `UPDATE OR IGNORE interview_prep SET job_id = ? WHERE job_id = ?`, intoID, dupID); err != nil {
		return err
	}
	// A star on the duplicate moves to the job that stays visible.
	if model.UserState(state) == model.StateSaved {
		r, err := tx.ExecContext(ctx, `UPDATE jobs SET user_state = 'saved' WHERE id = ? AND user_state = 'new'`, intoID)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n > 0 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO job_state_history(job_id, from_state, to_state, at) VALUES (?, 'new', 'saved', ?)`, intoID, now); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM job_flags WHERE job_id = ?`, dupID); err != nil {
		return err
	}
	// The kept job stands for the copy, which may be the one still online.
	if err := reopenMerged(ctx, tx, `m.into_id = ?`, intoID); err != nil {
		return err
	}
	return tx.Commit()
}

// UnmergeJob makes a merged job visible again.
func (s *Store) UnmergeJob(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var kept int64
	err = tx.QueryRowContext(ctx, `SELECT into_id FROM job_merges WHERE job_id = ?`, id).Scan(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM job_merges WHERE job_id = ?`, id); err != nil {
		return err
	}
	// The copy may have been the only posting that kept the other job open, and
	// its own posting may be gone since.
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET closed = 1 WHERE id IN (?, ?) AND EXISTS (SELECT 1 FROM job_sources s WHERE s.job_id = jobs.id) `+noActivePosting, kept, id); err != nil {
		return err
	}
	return tx.Commit()
}

// KeptJob returns the job that stands for id: the one it was merged into, or
// id itself.
func (s *Store) KeptJob(ctx context.Context, id int64) (int64, error) {
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT into_id FROM job_merges WHERE job_id = ?), ?)`, id, id).Scan(&id)
	return id, err
}

// JobIDBySource finds the job a posting (source + source id) belongs to.
func (s *Store) JobIDBySource(ctx context.Context, source, sourceID string) (int64, bool, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT job_id FROM job_sources WHERE source = ? AND source_id = ? LIMIT 1`, source, sourceID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}
