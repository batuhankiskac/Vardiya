package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// qualityDescLimit bounds the description text loaded per job for the scan.
const qualityDescLimit = 6000

// QualityJobRow is one job row as the quality scan reads it: pure column
// data, no rule. The scan orchestrator (internal/qualityscan) maps these rows
// onto the rule input type and applies the quality rules outside the store.
type QualityJobRow struct {
	ID          int64
	Source      string
	Title       string
	Company     string
	CompanySlug string
	City        string
	URL         string
	ApplyURL    string
	Description string
	PostedAt    string
	DeadlineAt  string // the user's own first
	LastSeenAt  string
	Closed      bool
	Hidden      bool
	// CompanyLastSuccess is the time of the last successful fetch of the
	// job's board ("" for jobs that have no board: manual, e-mail).
	CompanyLastSuccess string
}

// A kept job stands for its merged copies: it is as fresh as the newest of those
// that are online, and open as long as one of them names a deadline. A deadline
// years away says nothing (see quality.StillOpen).
const (
	onlineCopy = `FROM job_merges m JOIN jobs d ON d.id = m.job_id
		WHERE m.into_id = j.id AND EXISTS (SELECT 1 FROM job_sources s WHERE s.job_id = d.id AND s.active = 1)`
	freshPosted   = `CASE WHEN j.posted_at = '' THEN '' ELSE max(j.posted_at, COALESCE((SELECT MAX(d.posted_at) ` + onlineCopy + `), '')) END`
	farDeadline   = `strftime('%Y-%m-%dT%H:%M:%SZ', 'now', '+180 days')`
	copyDeadline  = `COALESCE((SELECT MAX(d.deadline_at) ` + onlineCopy + ` AND d.deadline_at < ` + farDeadline + `), '')`
	freshDeadline = `CASE WHEN j.deadline_at < ` + farDeadline + ` THEN max(j.deadline_at, ` + copyDeadline + `) ELSE COALESCE(NULLIF(` + copyDeadline + `, ''), j.deadline_at) END`
)

// QualityJobRows loads every visible (not merged away) job in the shape the
// quality scan needs. A job whose merged copy is online has no board to be
// missing from.
func (s *Store) QualityJobRows(ctx context.Context) ([]QualityJobRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.source, j.title, j.company, j.company_slug, j.city,
		j.url, j.apply_url, substr(j.description_text, 1, ?), `+freshPosted+`,
		COALESCE(NULLIF((SELECT t.deadline_at FROM job_tracking t WHERE t.job_id = j.id), ''), `+freshDeadline+`),
		max(j.last_seen_at, COALESCE((SELECT MAX(d.last_seen_at) `+onlineCopy+`), '')), j.closed, j.user_state = 'hidden',
		CASE WHEN EXISTS (SELECT 1 FROM job_merges m JOIN job_sources s ON s.job_id = m.job_id WHERE m.into_id = j.id AND s.active = 1)
			THEN '' ELSE COALESCE(c.last_success_at, '') END
		FROM jobs j LEFT JOIN companies c ON c.slug = j.company_slug
		WHERE j.id NOT IN (SELECT job_id FROM job_merges)`, qualityDescLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []QualityJobRow
	for rows.Next() {
		var j QualityJobRow
		var closed int
		if err := rows.Scan(&j.ID, &j.Source, &j.Title, &j.Company, &j.CompanySlug, &j.City,
			&j.URL, &j.ApplyURL, &j.Description, &j.PostedAt, &j.DeadlineAt, &j.LastSeenAt, &closed, &j.Hidden, &j.CompanyLastSuccess); err != nil {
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

// CloseCandidate is one job the scan may close: it carries the flag code and
// was new, open, dated, untracked and unapplied when read. PostedAt is the
// posted_at, DeadlineAt the deadline (both with those of merged copies); CloseGuarded re-checks both, so a
// concurrent refresh that changed one wins.
type CloseCandidate struct {
	ID         int64
	PostedAt   string
	DeadlineAt string
}

// CloseCandidates returns the jobs carrying flagCode that are candidates for
// an automatic close: user_state 'new', not closed, posted_at known, no
// tracking row and no application. A posting the user added by hand was online
// when they did, whatever date it carries. Which of them are actually old enough is
// the caller's rule, not the store's.
func (s *Store) CloseCandidates(ctx context.Context, flagCode string) ([]CloseCandidate, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, `+freshPosted+`, `+freshDeadline+`
		FROM jobs j
		JOIN job_flags f ON f.job_id = j.id AND f.code = ?
		WHERE j.user_state = 'new' AND j.closed = 0 AND j.posted_at <> '' AND j.source <> 'manual'
			AND NOT EXISTS (SELECT 1 FROM job_tracking t WHERE t.job_id = j.id)
			AND NOT EXISTS (SELECT 1 FROM applications a WHERE a.job_id = j.id)`, flagCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CloseCandidate
	for rows.Next() {
		var c CloseCandidate
		if err := rows.Scan(&c.ID, &c.PostedAt, &c.DeadlineAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CloseGuarded marks the candidate jobs as closed inside one transaction,
// re-checking every mutable condition (state, closed, flag, posted_at,
// tracking, application) in the guarded UPDATE, so a user save that landed
// between CloseCandidates and this call wins. Returns the number of jobs
// newly closed.
func (s *Store) CloseGuarded(ctx context.Context, cands []CloseCandidate, flagCode string) (int, error) {
	if len(cands) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `UPDATE jobs AS j SET `+closeJob+`
		WHERE id = ? AND user_state = 'new' AND closed = 0 AND `+freshPosted+` = ? AND `+freshDeadline+` = ?
			AND EXISTS (SELECT 1 FROM job_flags WHERE job_id = ? AND code = ?)
			AND NOT EXISTS (SELECT 1 FROM job_tracking WHERE job_id = ?)
			AND NOT EXISTS (SELECT 1 FROM applications WHERE job_id = ?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	closed := 0
	for _, c := range cands {
		res, err := stmt.ExecContext(ctx, c.ID, c.PostedAt, c.DeadlineAt, c.ID, flagCode, c.ID, c.ID)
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

// queryJobFlags reads the stored flags of one job on an arbitrary querier, so
// callers that hold a transaction can read the flags inside it.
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
		return i18n.NewError("store.thisJobIsTrackedIt", i18n.L(i18n.KeyState(state)))
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM applications WHERE job_id = ?`, dupID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return i18n.NewError("store.thisJobHasAnApplication")
	}
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM jobs WHERE id = ? AND TRIM(COALESCE(notes, '')) <> '')
		+ (SELECT COUNT(*) FROM job_tracking WHERE job_id = ? AND next_action || next_action_at || contact || deadline_at <> '')
		+ (SELECT COUNT(*) FROM company_notes WHERE company_slug = '`+jobKey+`' || ?)`, dupID, dupID, dupID).Scan(&n); err != nil {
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
	reminded, err := moveReminded(ctx, tx, dupID, intoID)
	if err != nil {
		return err
	}
	// Whatever was merged into the duplicate follows it. What those merges changed
	// there is no longer theirs to undo.
	if _, err := tx.ExecContext(ctx, `UPDATE job_merges SET into_id = ?, star_from = '', star_to = '', star_row = 0, star_work = '', old_deadline = NULL, old_deadline_src = '', old_fields = '', text_given = 0, given_text = '', old_text = '', old_html = '' WHERE into_id = ?`, intoID, dupID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO job_merges(job_id, into_id, merged_at, reminded) VALUES (?,?,?,?)
		ON CONFLICT(job_id) DO UPDATE SET into_id = excluded.into_id, reminded = excluded.reminded, merged_at = excluded.merged_at, star_from = '', star_row = 0, star_work = '', star_to = '', old_deadline = NULL, old_deadline_src = '', old_fields = '', text_given = 0, given_text = '', old_text = '', old_html = ''`, dupID, intoID, now, reminded); err != nil {
		return err
	}
	if model.UserState(state) == model.StateSaved {
		if err := moveStar(ctx, tx, dupID, intoID, now); err != nil {
			return err
		}
	}
	// So does a deadline one of them had given it.
	var copied, online bool
	var given, has, by string
	if err := tx.QueryRowContext(ctx, `SELECT `+deadlineSrc+` = '`+SrcCopy+`', `+givesDeadline+`, deadline_at FROM jobs WHERE id = ?`, dupID).Scan(&copied, &online, &given); err != nil {
		return err
	}
	if copied {
		if err := setDeadline(ctx, tx, dupID, "", ""); err != nil {
			return err
		}
	}
	if err := moveDeadline(ctx, tx, dupID, intoID); err != nil {
		return err
	}
	if copied {
		if err := nextDeadline(ctx, tx, intoID); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT deadline_at, COALESCE(`+deadlineSrc+`, '') FROM jobs WHERE id = ?`, intoID).Scan(&has, &by); err != nil {
			return err
		}
		if online && has == "" && by != SrcUser { // the copy that named it has gone, but this job was shown with it
			if err := setDeadline(ctx, tx, intoID, given, SrcCopy); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE job_merges SET old_deadline = '', old_deadline_src = '' WHERE job_id = COALESCE(
				(SELECT m.job_id FROM job_merges m JOIN jobs j ON j.id = m.job_id WHERE m.into_id = ? AND j.deadline_at = ? ORDER BY j.id LIMIT 1), ?)`, intoID, given, dupID); err != nil {
				return err
			}
		}
	}
	if err := moveFields(ctx, tx, dupID, intoID); err != nil {
		return err
	}
	if err := moveText(ctx, tx, dupID, intoID); err != nil {
		return err
	}
	for _, id := range []int64{dupID, intoID} { // what the duplicate had from its own copies goes along
		if err := fillSalary(ctx, tx, id); err != nil {
			return err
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

// moveReminded gives the job that stays the reminder marks of a merged copy: a deadline the
// user was reminded of is no new one under the other ID (keys: package remind). It returns
// those that were new there, for UnmergeJob. What an earlier merge had brought the copy is
// taken from it and stays noted with that merge, which follows it.
func moveReminded(ctx context.Context, tx *sql.Tx, dupID, intoID int64) (string, error) {
	const prefix = "remind:deadline:%d:"
	from, to := fmt.Sprintf(prefix, dupID), fmt.Sprintf(prefix, intoID)
	fresh := map[string]bool{}
	rows, err := tx.QueryContext(ctx, `INSERT OR IGNORE INTO notified(key, at) SELECT ?2 || substr(key, length(?1) + 1), at
		FROM notified WHERE substr(key, 1, length(?1)) = ?1 RETURNING substr(key, length(?2) + 1)`, from, to)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return "", err
		}
		fresh[k] = true
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	earlier := map[int64][]string{}
	merges, err := tx.QueryContext(ctx, `SELECT m.job_id, k.value FROM job_merges m, json_each(m.reminded) k WHERE m.into_id = ? ORDER BY m.job_id`, dupID)
	if err != nil {
		return "", err
	}
	defer merges.Close()
	for merges.Next() {
		var id int64
		var k string
		if err := merges.Scan(&id, &k); err != nil {
			return "", err
		}
		earlier[id] = append(earlier[id], k)
	}
	if err := merges.Err(); err != nil {
		return "", err
	}
	for id, keys := range earlier {
		left := []string{}
		for _, k := range keys {
			if _, err := tx.ExecContext(ctx, `DELETE FROM notified WHERE key = ?`, from+k); err != nil {
				return "", err
			}
			if fresh[k] {
				left = append(left, k)
				delete(fresh, k)
			}
		}
		b, err := json.Marshal(left)
		if err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE job_merges SET reminded = ? WHERE job_id = ?`, string(b), id); err != nil {
			return "", err
		}
	}
	b, err := json.Marshal(slices.AppendSeq([]string{}, maps.Keys(fresh)))
	return string(b), err
}

// takeRemindedBack removes the marks a merge had brought the kept job: nobody was reminded of
// that posting. One that another merged copy has as well becomes that one's.
func takeRemindedBack(ctx context.Context, tx *sql.Tx, kept int64, reminded string) error {
	var keys []string
	_ = json.Unmarshal([]byte(reminded), &keys)
	for _, k := range keys {
		r, err := tx.ExecContext(ctx, `UPDATE job_merges SET reminded = json_insert(reminded, '$[#]', ?1) WHERE job_id = (SELECT m.job_id FROM job_merges m
			WHERE m.into_id = ?2 AND EXISTS (SELECT 1 FROM notified WHERE key = 'remind:deadline:' || m.job_id || ':' || ?1) ORDER BY m.job_id LIMIT 1)`, k, kept)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n > 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM notified WHERE key = 'remind:deadline:' || ? || ':' || ?`, kept, k); err != nil {
			return err
		}
	}
	return nil
}

// moveStar gives the star of a merged copy to the job that stays visible. A
// hidden one comes back: with the application it had, or else as saved.
func moveStar(ctx context.Context, tx *sql.Tx, dupID, intoID int64, now string) error {
	var kept, before model.UserState
	if err := tx.QueryRowContext(ctx, `SELECT user_state, COALESCE((SELECT CASE WHEN to_state = 'hidden' THEN from_state END
		FROM job_state_history WHERE job_id = jobs.id ORDER BY id DESC LIMIT 1), '') FROM jobs WHERE id = ?`, intoID).Scan(&kept, &before); err != nil {
		return err
	}
	switch {
	case kept == model.StateHidden && before != model.StateNew && before != model.StateHidden && model.ValidUserState(before):
		if _, err := dropHiding(ctx, tx, intoID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET user_state = ? WHERE id = ?`, before, intoID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE job_merges SET star_from = 'hidden', star_to = ?,
			star_row = COALESCE((SELECT MAX(id) FROM job_state_history WHERE job_id = ?), 0) WHERE job_id = ?`, before, intoID, dupID)
		return err
	case kept != model.StateNew && kept != model.StateHidden:
		return nil
	}
	work, err := workMark(ctx, tx, intoID)
	if err != nil {
		return err
	}
	r, err := tx.ExecContext(ctx, `INSERT INTO job_state_history(job_id, from_state, to_state, at) VALUES (?, ?, 'saved', ?)`, intoID, kept, now)
	if err != nil {
		return err
	}
	row, err := r.LastInsertId()
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET user_state = 'saved' WHERE id = ?`, intoID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE job_merges SET star_from = ?, star_row = ?, star_work = ? WHERE job_id = ?`, kept, row, work, dupID)
	return err
}

// workMark is a mark of what the user wrote at a job, "" when that is nothing.
func workMark(ctx context.Context, tx *sql.Tx, id int64) (string, error) {
	var notes, tracking, prep string
	var apps int
	if err := tx.QueryRowContext(ctx, `SELECT TRIM(COALESCE(notes, '')), COALESCE((SELECT CASE WHEN t.next_action || t.next_action_at || t.contact || t.deadline_at <> ''
		THEN json_array(t.next_action, t.next_action_at, t.contact, t.deadline_at) END FROM job_tracking t WHERE t.job_id = jobs.id), ''),
		(SELECT COUNT(*) FROM applications a WHERE a.job_id = jobs.id),
		COALESCE((SELECT updated_at FROM interview_prep p WHERE p.job_id = jobs.id), '') FROM jobs WHERE id = ?`, id).Scan(&notes, &tracking, &apps, &prep); err != nil {
		return "", err
	}
	if notes == "" && tracking == "" && apps == 0 && prep == "" {
		return "", nil
	}
	mark := fmt.Sprintf("%q %s %d", notes, tracking, apps)
	if prep != "" { // else as before: marks are stored
		mark += " " + prep
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(mark))), nil
}

// takeStarBack undoes moveStar, unless the user has done something with the job
// since. While another saved copy is merged into it the star is that one's.
func takeStarBack(ctx context.Context, tx *sql.Tx, kept int64, from, to, work string, row int64) error {
	var last int64
	var state string
	if err := tx.QueryRowContext(ctx, `SELECT user_state, COALESCE((SELECT MAX(id) FROM job_state_history WHERE job_id = jobs.id), 0) FROM jobs WHERE id = ?`, kept).Scan(&state, &last); err != nil {
		return err
	}
	want := to
	if want == "" {
		want = string(model.StateSaved)
	}
	if last != row || state != want {
		return nil
	}
	if to == "" { // notes, a next step or a contact are the user's work as well
		if now, err := workMark(ctx, tx, kept); err != nil || now != "" && now != work {
			return err
		}
	}
	r, err := tx.ExecContext(ctx, `UPDATE job_merges SET star_from = ?, star_to = ?, star_work = ?, star_row = ? WHERE job_id =
		(SELECT m.job_id FROM job_merges m JOIN jobs d ON d.id = m.job_id WHERE m.into_id = ? AND d.user_state = 'saved' ORDER BY m.job_id LIMIT 1)`, from, to, work, row, kept)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n > 0 {
		return nil
	}
	if to != "" { // it was hidden with an application behind it
		_, err = tx.ExecContext(ctx, `INSERT INTO job_state_history(job_id, from_state, to_state, at) VALUES (?, ?, ?, ?)`, kept, to, from, now())
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM job_state_history WHERE id = ?`, row)
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE jobs SET user_state = ? WHERE id = ?`, from, kept)
	return err
}

const deadlineSrc = `COALESCE(CASE WHEN json_valid(field_src) THEN json_extract(field_src, '$.deadline') END, '')`

// givesDeadline: a copy that is online with a deadline ahead.
const givesDeadline = `(deadline_at > strftime('%Y-%m-%dT%H:%M:%SZ', 'now') AND deadline_at < ` + farDeadline + `
	AND EXISTS (SELECT 1 FROM job_sources s WHERE s.job_id = jobs.id AND s.active = 1))`

// moveDeadline gives a deadline the user typed into the fields of the copy to the
// kept job, unless that has one of the user too. A kept posting that names none gets
// that of a copy that is online: it stands for both, and reminders read it there. Of all
// copies only the one that gave the deadline keeps what the job had before.
func moveDeadline(ctx context.Context, tx *sql.Tx, dupID, intoID int64) error {
	var typed, src, old, oldSrc string
	const read = `SELECT deadline_at, ` + deadlineSrc + ` FROM jobs WHERE id = ?`
	if err := tx.QueryRowContext(ctx, read, dupID).Scan(&typed, &src); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, read, intoID).Scan(&old, &oldSrc); err != nil {
		return err
	}
	if typed == "" || oldSrc == "user" {
		return nil
	}
	if src != "user" {
		var ahead bool
		if err := tx.QueryRowContext(ctx, `SELECT `+givesDeadline+` FROM jobs WHERE id = ?`, dupID).Scan(&ahead); err != nil || !ahead || old != "" {
			return err
		}
		src = SrcCopy
	}
	if err := setDeadline(ctx, tx, intoID, typed, src); err != nil {
		return err
	}
	if oldSrc == SrcCopy {
		if err := tx.QueryRowContext(ctx, `SELECT old_deadline, old_deadline_src FROM job_merges WHERE into_id = ? AND old_deadline IS NOT NULL AND job_id <> ?`, intoID, dupID).Scan(&old, &oldSrc); errors.Is(err, sql.ErrNoRows) {
			old, oldSrc = "", ""
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE job_merges SET old_deadline = NULL, old_deadline_src = '' WHERE into_id = ?`, intoID); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE job_merges SET old_deadline = ?, old_deadline_src = ? WHERE job_id = ?`, old, oldSrc, dupID)
	return err
}

// takeDeadlineBack undoes moveDeadline, unless the deadline was changed since.
func takeDeadlineBack(ctx context.Context, tx *sql.Tx, dupID, kept int64, old, oldSrc string) error {
	var same bool
	if err := tx.QueryRowContext(ctx, `SELECT `+deadlineSrc+` = '`+SrcCopy+`' OR `+deadlineSrc+` = 'user' AND deadline_at IS (SELECT deadline_at FROM jobs WHERE id = ? AND `+deadlineSrc+` = 'user') FROM jobs WHERE id = ?`, dupID, kept).Scan(&same); err != nil || !same {
		return err
	}
	if err := setDeadline(ctx, tx, kept, old, oldSrc); err != nil {
		return err
	}
	return nextDeadline(ctx, tx, kept)
}

// nextDeadline gives kept the deadline of a copy that is merged into it, if one has any.
func nextDeadline(ctx context.Context, tx *sql.Tx, kept int64) error {
	var other int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM jobs WHERE id IN (SELECT job_id FROM job_merges WHERE into_id = ?) AND deadline_at <> ''
		AND (`+deadlineSrc+` = 'user' OR `+givesDeadline+`) ORDER BY `+deadlineSrc+` = 'user' DESC, id LIMIT 1`, kept).Scan(&other)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return moveDeadline(ctx, tx, other, kept)
}

func setDeadline(ctx context.Context, tx *sql.Tx, id int64, at, src string) error {
	_, err := tx.ExecContext(ctx, `UPDATE jobs SET deadline_at = ?1, field_src = CASE WHEN ?2 = '' THEN json_remove(f, '$.deadline') ELSE json_set(f, '$.deadline', ?2) END
		FROM (SELECT CASE WHEN json_valid(field_src) THEN field_src ELSE '{}' END AS f FROM jobs WHERE id = ?3) WHERE id = ?3`, at, src, id)
	if err != nil {
		return err
	}
	return rejudge(ctx, tx, id)
}

// UnmergeJob makes a merged job visible again.
func (s *Store) UnmergeJob(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var kept int64
	var reminded, starFrom, starTo, starWork, oldSrc, oldFields, givenText, oldText, oldHTML string
	var starRow int64
	var textGiven bool
	var old sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT into_id, reminded, star_from, star_to, star_work, star_row, old_deadline, old_deadline_src, old_fields, text_given, given_text, old_text, old_html FROM job_merges WHERE job_id = ?`, id).Scan(
		&kept, &reminded, &starFrom, &starTo, &starWork, &starRow, &old, &oldSrc, &oldFields, &textGiven, &givenText, &oldText, &oldHTML)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM job_merges WHERE job_id = ?`, id); err != nil {
		return err
	}
	if starFrom != "" {
		if err := takeStarBack(ctx, tx, kept, starFrom, starTo, starWork, starRow); err != nil {
			return err
		}
	}
	if old.Valid {
		if err := takeDeadlineBack(ctx, tx, id, kept, old.String, oldSrc); err != nil {
			return err
		}
	}
	if err := takeFieldsBack(ctx, tx, id, kept, oldFields); err != nil {
		return err
	}
	if textGiven {
		if err := takeTextBack(ctx, tx, id, kept, givenText, oldText, oldHTML); err != nil {
			return err
		}
	}
	if err := fillSalary(ctx, tx, kept); err != nil {
		return err
	}
	if err := takeRemindedBack(ctx, tx, kept, reminded); err != nil {
		return err
	}
	// The copy may have been the only posting that kept the other job open, and
	// its own posting may be gone since.
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET `+closeJob+` WHERE id IN (?, ?) AND EXISTS (SELECT 1 FROM job_sources s WHERE s.job_id = jobs.id) `+noActivePosting, kept, id); err != nil {
		return err
	}
	return tx.Commit()
}

// OwnAddress returns the stored address of a job, where GetJob may give that of a
// merged copy.
func (s *Store) OwnAddress(ctx context.Context, id int64) (url, applyURL string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT url, apply_url FROM jobs WHERE id = ?`, id).Scan(&url, &applyURL)
	return url, applyURL, err
}

// KeptJob returns the job that stands for id: the one it was merged into, or
// id itself.
func (s *Store) KeptJob(ctx context.Context, id int64) (int64, error) {
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT into_id FROM job_merges WHERE job_id = ?), ?)`, id, id).Scan(&id)
	return id, err
}

// Posting is where a source has seen a job.
type Posting struct {
	JobID                int64
	Title, URL, ApplyURL string
}

// OpenPostingsAt returns the collected postings of open jobs (not those added
// by hand) whose address or application link contains host.
func (s *Store) OpenPostingsAt(ctx context.Context, host string) ([]Posting, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.job_id, j.title, s.url, s.apply_url
		FROM job_sources s JOIN jobs j ON j.id = s.job_id
		WHERE s.source <> 'manual' AND j.closed = 0 AND (instr(lower(s.url), ?1) > 0 OR instr(lower(s.apply_url), ?1) > 0)`, host)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Posting
	for rows.Next() {
		var p Posting
		if err := rows.Scan(&p.JobID, &p.Title, &p.URL, &p.ApplyURL); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PostingsNaming returns the postings of jobs that are open, or that the user keeps, whose address or application link contains part.
func (s *Store) PostingsNaming(ctx context.Context, part string) ([]Posting, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT job_id, url, apply_url FROM job_sources
		WHERE (instr(lower(url), lower(?1)) > 0 OR instr(lower(apply_url), lower(?1)) > 0)
			AND EXISTS (SELECT 1 FROM jobs j WHERE (j.closed = 0 OR j.user_state NOT IN ('`+string(model.StateNew)+`', '`+string(model.StateHidden)+`')) AND j.id = COALESCE((SELECT into_id FROM job_merges m WHERE m.job_id = job_sources.job_id), job_sources.job_id))`, part)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Posting
	for rows.Next() {
		var p Posting
		if err := rows.Scan(&p.JobID, &p.URL, &p.ApplyURL); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// HasCanonicalKey reports whether a job has this key.
func (s *Store) HasCanonicalKey(ctx context.Context, key string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE canonical_key = ?`, key).Scan(&n)
	return n > 0, err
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

// SourceIDsWith returns the ids of the postings of a source that contain part,
// oldest first.
func (s *Store) SourceIDsWith(ctx context.Context, source, part string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT source_id FROM job_sources WHERE source = ? AND instr(lower(source_id), lower(?)) > 0 ORDER BY first_seen_at, rowid`, source, part)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
