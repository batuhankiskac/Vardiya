package store

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// SettingProfileVersion aliases the model constant (see model/settings.go)
// for this package's existing callers; the literal has one owner.
const SettingProfileVersion = model.SettingProfileVersion

// staleExpr is a SQL expression (over jobs aliased j) that is 1 when the
// row has a match result computed against an older profile version. So has
// an exclusion in doubt (see rejudge) until it is settled.
const staleExpr = `(j.match_status <> '' AND j.match_profile <> COALESCE((SELECT value FROM settings WHERE key = '` + model.SettingProfileVersion + `'), ''))`

// MatchRow is a job as the matcher needs it, with the bookkeeping of its
// previous match result.
type MatchRow struct {
	Job         model.Job
	Status      string
	Profile     string // profile version of the stored result
	Hash        string // match_hash of the stored result
	Forced      bool   // scored on request although a hard filter excludes the job
	OwnDeadline bool   // the deadline is the one the user gave the application
	Reread      bool   // the AI read the posting (again) after the stored result
}

// MatchRows loads jobs for matching (no HTML) in the order of ids. Missing
// ids are skipped.
func (s *Store) MatchRows(ctx context.Context, ids []int64) ([]MatchRow, error) {
	out := make([]MatchRow, 0, len(ids))
	for _, id := range ids {
		var r MatchRow
		var j model.Job
		var src, remote, et, state, skillsReq, skillsNice, reqs, fieldSrc string
		var closed int
		err := s.db.QueryRowContext(ctx, `SELECT id, source, url, title, company, first_seen_at, department, location_text, city, country, remote,
			employment_type, seniority, description_text,
			COALESCE(NULLIF((SELECT t.deadline_at FROM job_tracking t WHERE t.job_id = jobs.id), ''), deadline_at), language, closed, user_state, role_category, summary,
			COALESCE(skills_required,''), COALESCE(skills_nice,''), COALESCE(requirements,''), extraction_status, field_src,
			match_status, match_profile, match_hash,
			COALESCE(CASE WHEN json_valid(match_reasons) THEN json_extract(match_reasons, '$.forced') END, 0),
			COALESCE(extracted_at, '') > COALESCE(matched_at, ''),
			EXISTS (SELECT 1 FROM job_tracking t WHERE t.job_id = jobs.id AND t.deadline_at <> '') FROM jobs WHERE id = ?`, id).Scan(
			&j.ID, &src, &j.URL, &j.Title, &j.Company, &j.FirstSeenAt, &j.Department, &j.LocationText, &j.City, &j.Country, &remote,
			&et, &j.Seniority, &j.DescriptionText, &j.DeadlineAt, &j.Language, &closed, &state, &j.RoleCategory, &j.Summary,
			&skillsReq, &skillsNice, &reqs, &j.ExtractionStatus, &fieldSrc,
			&r.Status, &r.Profile, &r.Hash, &r.Forced, &r.Reread, &r.OwnDeadline)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		j.Source, j.Remote, j.EmploymentType, j.UserState, j.Closed = model.ATS(src), model.Remote(remote), model.EmploymentType(et), model.UserState(state), closed == 1
		j.SkillsRequired, j.SkillsNice, j.Requirements, j.FieldSrc = decodeList(skillsReq), decodeList(skillsNice), decodeRequirements(reqs), parseFieldSrc(fieldSrc)
		r.Job = j
		out = append(out, r)
	}
	return out, nil
}

// MatchRecord is one stored match result.
type MatchRecord struct {
	Status  string
	Score   float64
	Pre     float64
	Reasons model.MatchReasons
	Profile string
	Hash    string
	At      string
	Title   string // when set, only stored while the job still has this title
}

// SaveMatch stores a match result on the job. ErrNotFound: the job is gone or
// no longer has r.Title.
func (s *Store) SaveMatch(ctx context.Context, id int64, r MatchRecord) error {
	b, err := json.Marshal(r.Reasons)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE jobs SET match_status = ?, match_score = ?, match_pre = ?, match_reasons = ?,
		match_profile = ?, match_hash = ?, matched_at = ? WHERE id = ? AND (? = '' OR title = ?)`,
		r.Status, r.Score, r.Pre, string(b), r.Profile, r.Hash, r.At, id, r.Title, r.Title)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// RankedMatchRow is a ranked job's stored score and reasons JSON, used by
// the post-hoc rescore pass.
type RankedMatchRow struct {
	ID      int64
	Score   float64
	Reasons string
}

// RankedMatches loads every job with match_status = 'ranked', ordered by id.
func (s *Store) RankedMatches(ctx context.Context) ([]RankedMatchRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, COALESCE(match_score, 0), COALESCE(match_reasons, '')
		FROM jobs WHERE match_status = 'ranked' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RankedMatchRow{}
	for rows.Next() {
		var r RankedMatchRow
		if err := rows.Scan(&r.ID, &r.Score, &r.Reasons); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpdateMatchScore updates a ranked job's score and reasons JSON without
// touching its rubric rows.
func (s *Store) UpdateMatchScore(ctx context.Context, id int64, score float64, reasons string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE jobs SET match_score = ?, match_reasons = ? WHERE id = ? AND match_status = 'ranked'`, score, reasons, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// MatchCounts reports how many jobs have a match result and how many of
// those are stale. Closed and hidden jobs are not matched again by default, so
// they do not count as stale; merged copies do not count at all. scores false
// (no provider) leaves out provider scores: they are kept and cannot be renewed.
func (s *Store) MatchCounts(ctx context.Context, scores bool) (matched, stale int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(`+staleOpen+` AND (? OR j.match_status <> 'ranked')), 0)
		FROM jobs j WHERE j.match_status <> '' AND j.id NOT IN (SELECT job_id FROM job_merges)`, scores).Scan(&matched, &stale)
	return
}

// staleOpen is a stale result that is matched again.
const staleOpen = staleExpr + ` AND j.closed = 0 AND j.user_state <> 'hidden'`

// StaleMatchIDs returns the jobs MatchCounts reports as stale, newest first
// (max limit).
func (s *Store) StaleMatchIDs(ctx context.Context, scores bool, limit int) ([]int64, error) {
	return s.jobIDs(ctx, `SELECT j.id FROM jobs j WHERE j.match_status <> '' AND j.id NOT IN (SELECT job_id FROM job_merges)
		AND `+staleOpen+` AND (? OR j.match_status <> 'ranked') ORDER BY j.id DESC LIMIT ?`, scores, limit)
}

// JobIDs returns the ids of jobs matching f in the filter's order (max limit).
func (s *Store) JobIDs(ctx context.Context, f model.JobFilter, limit int) ([]int64, error) {
	where, args := buildWhere(s.withHome(f), dimNone)
	q := `SELECT j.id FROM jobs j WHERE ` + where + ` ORDER BY ` + orderBy(f.Sort)
	if limit > 0 {
		q += fmt.Sprintf(` LIMIT %d`, limit)
	}
	return s.jobIDs(ctx, q, args...)
}

// MatchTargets is JobIDs with the jobs that were never looked at first: a list longer than
// one run is done after some.
func (s *Store) MatchTargets(ctx context.Context, f model.JobFilter, limit int) ([]int64, error) {
	where, args := buildWhere(s.withHome(f), dimNone)
	return s.jobIDs(ctx, `SELECT j.id FROM jobs j WHERE `+where+` ORDER BY j.match_status <> '', `+orderBy(f.Sort)+fmt.Sprintf(` LIMIT %d`, limit), args...)
}

func (s *Store) jobIDs(ctx context.Context, q string, args ...any) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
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

// EmbeddingGet returns cached vectors for the given text keys.
func (s *Store) EmbeddingGet(ctx context.Context, modelName string, keys []string) (map[string][]float32, error) {
	out := map[string][]float32{}
	for _, k := range keys {
		var blob []byte
		err := s.db.QueryRowContext(ctx, `SELECT vec FROM embeddings WHERE key = ? AND model = ?`, k, modelName).Scan(&blob)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[k] = decodeVec(blob)
	}
	return out, nil
}

// EmbeddingPut caches vectors (key -> vector) for a model.
func (s *Store) EmbeddingPut(ctx context.Context, modelName string, vecs map[string][]float32, at string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, v := range vecs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO embeddings(key, model, dim, vec, created_at) VALUES (?,?,?,?,?)
			ON CONFLICT(key, model) DO UPDATE SET vec = excluded.vec, dim = excluded.dim, created_at = excluded.created_at`,
			k, modelName, len(v), encodeVec(v), at); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func encodeVec(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(f))
	}
	return b
}

func decodeVec(b []byte) []float32 {
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v
}

// rejudge puts the exclusion of a job in doubt after a field the hard filters read
// has changed: match.Recheck decides. The mark stays until then, as most of these
// jobs are excluded still. A score stays.
func rejudge(ctx context.Context, tx *sql.Tx, id int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET match_profile = '' WHERE id = ? AND match_status = 'filtered_out'`, id); err != nil {
		return err
	}
	// The autopilot looks again at a job kept out by a profile that is not the present one.
	_, err := tx.ExecContext(ctx, `UPDATE autopilot_jobs SET profile_version = '?' WHERE job_id = ? AND stage = 'skipped' AND profile_version <> ''`, id)
	return err
}

// DoubtedMatchIDs returns the excluded jobs that rejudge put in doubt.
func (s *Store) DoubtedMatchIDs(ctx context.Context) ([]int64, error) {
	return s.jobIDs(ctx, `SELECT id FROM jobs WHERE `+doubted+` ORDER BY id`)
}

// ClearExclusion takes back the exclusion of a job: it is matched again like a new one.
func (s *Store) ClearExclusion(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE jobs SET match_status = '', match_score = NULL, match_reasons = NULL, match_pre = 0,
		match_profile = '', match_hash = '', matched_at = '' WHERE id = ? AND `+doubted, id)
	return err
}

// doubted is an exclusion rejudge has put in doubt. A score that arrives while it
// is being settled wins.
const doubted = `match_status = 'filtered_out' AND match_profile = ''`

// KeepExclusion stores that a job in doubt is excluded still.
func (s *Store) KeepExclusion(ctx context.Context, id int64, r MatchRecord) error {
	_, err := s.db.ExecContext(ctx, `UPDATE jobs SET match_reasons = ?, match_profile = ?, matched_at = ? WHERE id = ? AND `+doubted, mustJSON(r.Reasons), r.Profile, r.At, id)
	return err
}

// UnscoredIDs returns the ids of open, untriaged jobs without a score, newest
// first: never matched, or only pre-filtered because the run stopped before
// them or the provider gave no answer. Those without a text cannot be scored
// and are left out unless textless is set. total is the full count; ids is capped at
// limit so callers can bound the work they do per id.
func (s *Store) UnscoredIDs(ctx context.Context, textless bool, limit int) (ids []int64, total int, err error) {
	where := `closed = 0 AND user_state = 'new' AND (match_status = '' OR match_status = 'prefiltered' AND (? OR length(trim(description_text)) >= ` + strconv.Itoa(contract.MinPostingText) + `)) AND id NOT IN (SELECT job_id FROM job_merges)`
	// The total and the id page are one logical read; run both in a single
	// short transaction so a concurrent commit cannot tear them.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE `+where, textless).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM jobs WHERE `+where+` ORDER BY first_seen_at DESC, id DESC LIMIT ?`, textless, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, 0, err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()
	if err = tx.Commit(); err != nil {
		return nil, 0, err
	}
	return ids, total, nil
}
