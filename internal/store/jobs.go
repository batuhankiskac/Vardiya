package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// ErrNotFound is returned when a requested row does not exist. It aliases the
// model sentinel so port consumers (e.g. internal/llm) and store callers share
// one error identity without store importing them.
var ErrNotFound = model.ErrNotFound

// ApplyResult summarizes one ApplyFetch call.
type ApplyResult struct {
	Inserted int // jobs seen for the first time
	Updated  int // existing jobs refreshed
	Closed   int // jobs of this company that are now closed
}

// ApplyFetch stores the jobs returned by one successful, complete fetch of a
// company's board, all in one transaction:
//
//   - each job is upserted by canonical_key; first_seen_at, user_state and
//     notes of existing jobs are never touched, closed is reset to 0;
//   - each of the job's postings is upserted into job_sources (active=1);
//   - postings of this company not present in jobs become inactive, and jobs of this company with no active posting left
//     are marked closed.
//
// Callers must only pass a complete board listing: a partial listing would
// close jobs that are still open. jobs must already be deduplicated by
// canonical key (collect.Dedup); a repeated key here just updates twice.
func (s *Store) ApplyFetch(ctx context.Context, companySlug, seenAt string, jobs []model.Job) (ApplyResult, error) {
	var res ApplyResult
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	// Deactivate every posting of the company first; the upserts below
	// reactivate exactly the ones present in this listing. This does not
	// depend on clock resolution (two fetches in the same second still work).
	// Youthall stores the same employer slug and closes its own postings, so
	// they are not this board's to judge.
	if _, err := tx.ExecContext(ctx, `UPDATE job_sources SET active = 0 WHERE company_slug = ? AND source <> 'youthall'`, companySlug); err != nil {
		return res, err
	}
	listed := listedKeys(jobs)
	var left []int64
	for i := range jobs {
		j := &jobs[i]
		if j.CompanySlug != companySlug {
			return res, fmt.Errorf("job %q belongs to %q, not %q", j.Title, j.CompanySlug, companySlug)
		}
		if err := followRetitle(ctx, tx, j, listed, seenAt); err != nil {
			return res, err
		}
		id, inserted, err := upsertJob(ctx, tx, j, seenAt)
		if err != nil {
			return res, fmt.Errorf("upsert %q: %w", j.Title, err)
		}
		if inserted {
			res.Inserted++
		} else {
			res.Updated++
		}
		postings := j.Postings
		if len(postings) == 0 {
			postings = []model.Posting{{Source: j.Source, SourceID: j.SourceID, URL: j.URL, ApplyURL: j.ApplyURL}}
		}
		old, err := savePostings(ctx, tx, companySlug, id, postings, seenAt)
		if err != nil {
			return res, err
		}
		left = append(left, old...)
		if err := indexJob(ctx, tx, id, j); err != nil {
			return res, fmt.Errorf("index: %w", err)
		}
	}

	// Postings that are gone here, but were also read through a source of the same board that
	// is off or removed: nothing else would ever end them (KeySlug, CopiesApart).
	gone, err := tx.QueryContext(ctx, `SELECT s.rowid, s.job_id FROM job_sources o
		JOIN job_sources s ON s.source = o.source AND s.source_id = o.source_id AND s.company_slug <> o.company_slug AND (s.job_id = o.job_id OR s.url = o.url)
		WHERE o.company_slug = ? AND o.active = 0 AND s.active = 1 AND s.source <> 'youthall'
		AND s.company_slug NOT IN (SELECT slug FROM companies WHERE enabled = 1 AND disabled = 0)`, companySlug)
	if err != nil {
		return res, err
	}
	var ended []int64
	for gone.Next() {
		var row, id int64
		if err := gone.Scan(&row, &id); err != nil {
			gone.Close()
			return res, err
		}
		ended, left = append(ended, row), append(left, id)
	}
	gone.Close()
	if err := gone.Err(); err != nil {
		return res, err
	}
	if len(ended) > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE job_sources SET active = 0 WHERE rowid IN (SELECT value FROM json_each(?))`, mustJSON(ended)); err != nil {
			return res, err
		}
	}

	// A job seen on several boards carries the slug of only one of them.
	const ofBoard = `(SELECT job_id FROM job_sources WHERE company_slug = ?)`
	r, err := tx.ExecContext(ctx, `UPDATE jobs SET `+closeJob+`
		WHERE closed = 0 AND (company_slug = ? OR id IN `+ofBoard+`)
		`+noActivePosting, companySlug, companySlug)
	if err != nil {
		return res, err
	}
	if err := followMerged(ctx, tx, `(c.company_slug = ? OR c.id IN `+ofBoard+`)`, companySlug, companySlug); err != nil {
		return res, err
	}
	if err := closeLeft(ctx, tx, left); err != nil {
		return res, err
	}
	n, _ := r.RowsAffected()
	res.Closed = int(n)
	return res, tx.Commit()
}

// savePostings stores the postings of job id. A posting renamed to another
// known job leaves its old one: those jobs are returned for closeLeft.
func savePostings(ctx context.Context, tx *sql.Tx, slug string, id int64, postings []model.Posting, seenAt string) (left []int64, err error) {
	for _, p := range postings {
		var old int64
		err := tx.QueryRowContext(ctx, `SELECT job_id FROM job_sources WHERE source = ? AND company_slug = ? AND source_id = ?`,
			string(p.Source), slug, p.SourceID).Scan(&old)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err == nil && old != id {
			left = append(left, old)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO job_sources(source, company_slug, source_id, job_id, url, apply_url, first_seen_at, last_seen_at, active)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1)
			ON CONFLICT(source, company_slug, source_id) DO UPDATE SET
				job_id = excluded.job_id, url = excluded.url, apply_url = excluded.apply_url,
				last_seen_at = excluded.last_seen_at, active = 1`,
			string(p.Source), slug, p.SourceID, id, p.URL, p.ApplyURL, seenAt, seenAt); err != nil {
			return nil, fmt.Errorf("posting %s/%s: %w", p.Source, p.SourceID, err)
		}
	}
	return left, nil
}

// closeJob is the SET part that closes a job and notes when; one closed before
// keeps its time.
const closeJob = `closed = 1, closed_at = CASE WHEN closed = 1 THEN closed_at ELSE strftime('%Y-%m-%dT%H:%M:%SZ', 'now') END`

// closeLeft closes the jobs whose last online posting now belongs to another job.
func closeLeft(ctx context.Context, tx *sql.Tx, ids []int64) error {
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET `+closeJob+` WHERE id = ? `+noActivePosting, id); err != nil {
			return err
		}
		if err := followMerged(ctx, tx, `c.id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

// listedKeys is the set of canonical keys in one listing.
func listedKeys(jobs []model.Job) map[string]bool {
	m := make(map[string]bool, len(jobs))
	for i := range jobs {
		m[jobs[i].CanonicalKey] = true
	}
	return m
}

// followRetitle keeps a job when the employer edits the title or city of its
// posting: the canonical key is new, but the posting (source, board, id) is
// the only live one (or, for an opening published more than once, one of the
// only live ones) of a known job that is not listed under its own key any
// more. That job takes over the new key, with its state, notes and package.
func followRetitle(ctx context.Context, tx *sql.Tx, j *model.Job, listed map[string]bool, seenAt string) error {
	if j.SourceID == "" {
		return nil
	}
	own := []string{j.SourceID}
	for _, p := range j.Postings {
		if p.Source == j.Source && p.SourceID != "" {
			own = append(own, p.SourceID)
		}
	}
	var id int64
	var key, title, state, fieldSrc string
	err := tx.QueryRowContext(ctx, `SELECT j.id, j.canonical_key, j.title, j.user_state, j.field_src FROM job_sources s JOIN jobs j ON j.id = s.job_id
		WHERE s.source = ?1 AND s.company_slug = ?2 AND s.source_id IN (SELECT value FROM json_each(?3))
		AND NOT EXISTS (SELECT 1 FROM job_sources o WHERE o.job_id = j.id AND o.rowid <> s.rowid
			AND NOT (o.source = ?1 AND o.source_id IN (SELECT value FROM json_each(?3)))
			AND (o.active = 1 OR o.last_seen_at >= s.last_seen_at))
		AND NOT EXISTS (SELECT 1 FROM jobs k WHERE k.canonical_key = ?4)
		ORDER BY j.user_state = 'hidden', j.user_state = 'new', j.id LIMIT 1`,
		string(j.Source), j.CompanySlug, mustJSON(own), j.CanonicalKey).Scan(&id, &key, &title, &state, &fieldSrc)
	if errors.Is(err, sql.ErrNoRows) || err == nil && listed[key] {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE jobs SET canonical_key = ? WHERE id = ?`, j.CanonicalKey, id); err != nil {
		return err
	}
	was, is := strings.Split(key, "|"), strings.Split(j.CanonicalKey, "|")
	if len(was) < 3 || len(is) < 3 || was[2] == is[2] && (was[1] == is[1] || title == j.Title) {
		return nil // only the form of the key changed
	}
	// What was read from the old posting must not outrank the new one. A job the
	// user works with keeps its analysis; only a new place and the deadline are replaced.
	fresh := state == string(model.StateNew)
	src := parseFieldSrc(fieldSrc)
	unset := func(field, empty string) error {
		if src[field] == SrcUser || src[field] == SrcJSONLD {
			return nil
		}
		delete(src, field)
		if field == "deadline" {
			field = "deadline_at"
		}
		_, err := tx.ExecContext(ctx, `UPDATE jobs SET `+field+` = ? WHERE id = ?`, empty, id)
		return err
	}
	fields := map[string]string{}
	read := []string{"deadline"} // cleared only when the text was where they came from
	if was[2] != is[2] {
		fields["city"], fields["country"] = "", ""
	}
	if fresh {
		fields["employment_type"], fields["remote"] = string(model.EmploymentUnknown), string(model.RemoteUnknown)
		fields["seniority"], fields["role_category"] = "", ""
		read = append(read, "posted_at", "language")
	}
	for _, f := range read {
		if src[f] == SrcLLM {
			fields[f] = ""
		}
	}
	for f, empty := range fields {
		if err := unset(f, empty); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET field_src = ? WHERE id = ?`, encodeFieldSrc(src), id); err != nil {
		return err
	}
	if !fresh {
		return nil
	}
	if src["salary_text"] == SrcLLM {
		delete(src, "salary_text")
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET salary_text = '', field_src = ? WHERE id = ?`, encodeFieldSrc(src), id); err != nil {
			return err
		}
		if err := clearSalary(ctx, tx, id); err != nil {
			return err
		}
		if err := fillSalary(ctx, tx, id); err != nil {
			return err
		}
	}
	// What the user corrected by hand stays.
	var reqs string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(requirements, '') FROM jobs WHERE id = ?`, id).Scan(&reqs); err != nil {
		return err
	}
	old, kept := decodeRequirements(reqs), decodeRequirements("")
	var keep any // NULL
	for f, set := range map[string]func(){
		"class_years":       func() { kept.ClassYears = old.ClassYears },
		"graduation_window": func() { kept.GraduationWindow = old.GraduationWindow },
		"gpa_min":           func() { kept.GPAMin = old.GPAMin },
	} {
		if src[f] == SrcUser {
			set()
			keep = mustJSON(kept)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET extraction_status = '', extraction_error = '', summary = '', evidence = '',
		skills_required = NULL, skills_nice = NULL, requirements = ?, extracted_at = NULL,
		match_status = '', match_score = NULL, match_reasons = NULL, match_pre = 0, match_profile = '', match_hash = '', matched_at = ''
		WHERE id = ?`, keep, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE autopilot_jobs SET stage = 'new', reason = '', pre = 0, attempts = 0, notified_at = '',
		discovered_at = ?, updated_at = ? WHERE job_id = ?`, seenAt, seenAt, id)
	return err
}

// noActivePosting: neither the job nor a copy merged into it is online.
const noActivePosting = `AND NOT EXISTS (SELECT 1 FROM job_sources s WHERE s.job_id = jobs.id AND s.active = 1)
		AND NOT EXISTS (SELECT 1 FROM job_merges mm JOIN job_sources s ON s.job_id = mm.job_id WHERE mm.into_id = jobs.id AND s.active = 1)`

// followMerged closes or reopens the jobs that copies matching where (a
// condition on the copy c) were merged into. The kept job stands for them and
// may belong to another company board.
func followMerged(ctx context.Context, tx *sql.Tx, where string, args ...any) error {
	kept := `id IN (SELECT m.into_id FROM job_merges m JOIN jobs c ON c.id = m.job_id WHERE ` + where + `)`
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET `+closeJob+` WHERE closed = 0 AND `+kept+` `+noActivePosting, args...); err != nil {
		return err
	}
	return reopenMerged(ctx, tx, where, args...)
}

// reopenMerged is followMerged without the closing half.
func reopenMerged(ctx context.Context, tx *sql.Tx, where string, args ...any) error {
	kept := `id IN (SELECT m.into_id FROM job_merges m JOIN jobs c ON c.id = m.job_id WHERE ` + where + `)`
	_, err := tx.ExecContext(ctx, `UPDATE jobs SET closed = 0 WHERE closed = 1 AND `+kept+`
		AND EXISTS (SELECT 1 FROM job_merges mm JOIN job_sources s ON s.job_id = mm.job_id WHERE mm.into_id = jobs.id AND s.active = 1)`, args...)
	return err
}

// TouchCompany handles a "304 Not Modified" board: everything that was open
// is still open, so only last_seen_at moves forward.
func (s *Store) TouchCompany(ctx context.Context, companySlug, seenAt string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE job_sources SET last_seen_at = ? WHERE company_slug = ? AND active = 1`, seenAt, companySlug); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET last_seen_at = ? WHERE closed = 0
		AND (company_slug = ? OR id IN (SELECT job_id FROM job_sources WHERE company_slug = ? AND active = 1))`, seenAt, companySlug, companySlug); err != nil {
		return err
	}
	return tx.Commit()
}

// TouchJobs records that the postings of source with these jobs were still listed at seenAt.
func (s *Store) TouchJobs(ctx context.Context, source, seenAt string, ids []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	list := mustJSON(ids)
	if _, err := tx.ExecContext(ctx, `UPDATE job_sources SET last_seen_at = ? WHERE source = ? AND active = 1 AND job_id IN (SELECT value FROM json_each(?))`, seenAt, source, list); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET last_seen_at = ? WHERE closed = 0 AND id IN (SELECT value FROM json_each(?))`, seenAt, list); err != nil {
		return err
	}
	return tx.Commit()
}

// protectedFields are the columns an extraction, the user or structured
// JSON-LD may decide; a listing-only board refresh must not overwrite them.
var protectedFields = []string{"posted_at", "employment_type", "remote", "city", "country", "seniority", "language", "role_category", "deadline"}

// IsProtected reports whether src is a rank the collector must not override.
func IsProtected(src string) bool { return src == SrcLLM || src == SrcUser }

// field_src values, ordered by rank: user > jsonld > llm > (board/heuristic).
const (
	SrcUser   = "user"
	SrcJSONLD = "jsonld"
	SrcLLM    = "llm"
	SrcCopy   = "copy" // the deadline or pay of a merged copy, see moveDeadline and fillSalary
)

func parseFieldSrc(s string) map[string]string {
	m := map[string]string{}
	if s != "" {
		_ = json.Unmarshal([]byte(s), &m)
	}
	return m
}

func encodeFieldSrc(m map[string]string) string {
	if len(m) == 0 {
		return "{}"
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func upsertJob(ctx context.Context, tx *sql.Tx, j *model.Job, seenAt string) (id int64, inserted bool, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id FROM jobs WHERE canonical_key = ?`, j.CanonicalKey).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) && strings.ContainsAny(j.CanonicalKey, "+#") {
		// Rows from before "+" and "#" were part of the key: take over the one
		// with this very title, so its state and notes stay with the job.
		old := strings.NewReplacer("+", "", "#", "").Replace(j.CanonicalKey)
		err = tx.QueryRowContext(ctx, `SELECT id FROM jobs WHERE canonical_key = ? AND vardiya_fold(title) = vardiya_fold(?)`, old, j.Title).Scan(&id)
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE jobs SET canonical_key = ? WHERE id = ?`, j.CanonicalKey, id)
		}
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		r, err := tx.ExecContext(ctx, `INSERT INTO jobs(canonical_key, source, source_id, url, apply_url, title, company,
			company_slug, department, location_text, city, country, remote, employment_type, seniority,
			description_html, description_text, posted_at, deadline_at, salary_text, language,
			first_seen_at, last_seen_at, closed, user_state, role_category, field_src)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0,'new',?,?)`,
			j.CanonicalKey, string(j.Source), j.SourceID, j.URL, j.ApplyURL, j.Title, j.Company,
			j.CompanySlug, j.Department, j.LocationText, j.City, j.Country, string(j.Remote), string(j.EmploymentType), j.Seniority,
			j.DescriptionHTML, j.DescriptionText, j.PostedAt, j.DeadlineAt, j.SalaryText, j.Language,
			seenAt, seenAt, j.RoleCategory, encodeFieldSrc(withPayFrom(j)))
		if err != nil {
			return 0, false, err
		}
		id, err = r.LastInsertId()
		if err == nil && j.SalaryText != "" {
			// The structured columns arrive parsed from the calling layer
			// (collect.Normalize runs salary.ApplyToJob); an unreadable text
			// left them nil, which clears, as the old in-store parse did.
			err = writeSalaryFields(ctx, tx, id, j.SalaryMin, j.SalaryMax, j.SalaryCurrency, j.SalaryPeriod, j.SalaryNet)
		}
		return id, true, err
	case err != nil:
		return 0, false, err
	}

	// Keep what an extraction, the user or JSON-LD decided (field_src), and
	// record fresh structured-data provenance for the rest. A listing-only
	// refresh of a feed source carries no description or detail hints, so it
	// must not erase the stored detail or its FTS index entry.
	var cur struct {
		et, remote, city, country, seniority, language, role, deadline, src string
		descHTML, descText, posted, location, source, sourceID              string
	}
	if err := tx.QueryRowContext(ctx, `SELECT employment_type, remote, city, country, seniority, language,
		role_category, deadline_at, field_src, description_html, description_text, posted_at, location_text, source, source_id FROM jobs WHERE id = ?`, id).Scan(
		&cur.et, &cur.remote, &cur.city, &cur.country, &cur.seniority, &cur.language, &cur.role, &cur.deadline, &cur.src,
		&cur.descHTML, &cur.descText, &cur.posted, &cur.location, &cur.source, &cur.sourceID); err != nil {
		return 0, false, err
	}
	// A job that the listed source of the same board has too keeps the name used there: with
	// the two in turn the note on the employer would come and go.
	var listed string
	if err := tx.QueryRowContext(ctx, `SELECT c.name FROM job_sources s JOIN companies c ON c.slug = s.company_slug AND c.user_added = 0 AND c.countries <> ''
		WHERE s.job_id = ? AND s.source = ? AND s.source_id = ? AND s.active = 1 AND s.company_slug <> ? AND c.enabled = 1 AND c.disabled = 0
		AND EXISTS (SELECT 1 FROM companies u WHERE u.slug = ? AND u.user_added = 1)`,
		id, string(j.Source), j.SourceID, j.CompanySlug, j.CompanySlug).Scan(&listed); err == nil && listed != "" {
		j.Company = listed
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	src := parseFieldSrc(cur.src)
	paid := payFrom(j)
	if j.Source.IsFeed() {
		named := *j
		takeSalary(j, &model.Job{}) // one there afterwards is that of the job
		if err := keepEmployerPosting(ctx, tx, id, j); err != nil {
			return 0, false, err
		}
		if src["deadline"] == SrcCopy {
			j.DeadlineAt = named.DeadlineAt // that of the copy is not the employer's
		}
		if j.SalaryText == "" || src["salary_text"] == SrcCopy || named.SalaryText != "" && src[salaryFeed] == paid && src["salary_text"] != SrcLLM && src["salary_text"] != SrcUser {
			takeSalary(j, &named) // the job has none, a merged copy's or one of this very feed
		} else {
			paid = src[salaryFeed]
		}
	}
	gone, err := dropUnquoted(ctx, tx, id, j, src, seenAt)
	if err != nil {
		return 0, false, err
	}
	if gone["deadline"] {
		cur.deadline = ""
	}
	if gone["remote"] {
		cur.remote = string(model.RemoteUnknown)
	}
	if j.DescriptionHTML == "" && j.DescriptionText == "" && (cur.descHTML != "" || cur.descText != "") {
		j.DescriptionHTML, j.DescriptionText = cur.descHTML, cur.descText
		if cur.language != "" {
			j.Language = cur.language
		}
	}
	keep := func(field string) bool {
		old := src[field]
		if IsProtected(old) {
			return true
		}
		// A JSON-LD value survives a listing-only refresh that has no fresh
		// JSON-LD provenance; fresh JSON-LD (same rank) may still update it.
		return rank(old) > rank(j.FieldSrc[field])
	}
	if keep("employment_type") || (j.EmploymentType == model.EmploymentUnknown && cur.et != "" && cur.et != string(model.EmploymentUnknown)) {
		j.EmploymentType = model.EmploymentType(cur.et)
	}
	if keep("remote") || (j.Remote == model.RemoteUnknown && cur.remote != "" && cur.remote != string(model.RemoteUnknown)) {
		j.Remote = model.Remote(cur.remote)
	}
	if keep("city") || (j.City == "" && cur.city != "") {
		j.City = cur.city
	}
	if keep("country") || (j.Country == "" && cur.country != "") {
		j.Country = cur.country
	}
	if keep("seniority") || (j.Seniority == "" && cur.seniority != "") {
		j.Seniority = cur.seniority
	}
	if keep("language") || (j.Language == "" && cur.language != "") {
		j.Language = cur.language
	}
	if keep("role_category") || j.RoleCategory == "" {
		j.RoleCategory = cur.role
	}
	if j.DeadlineAt != "" && src["deadline"] == SrcCopy {
		delete(src, "deadline") // its own posting names one now
	}
	if j.SalaryText != "" && src["salary_text"] == SrcCopy {
		delete(src, "salary_text")
	}
	if j.SalaryText != "" {
		if delete(src, salaryFeed); paid != "" {
			src[salaryFeed] = paid
		}
	}
	if keep("deadline") || (j.DeadlineAt == "" && cur.deadline != "") {
		j.DeadlineAt = cur.deadline
	}
	if keep("posted_at") || (j.PostedAt == "" && cur.posted != "") {
		j.PostedAt = cur.posted
	}
	for _, f := range protectedFields {
		if keep(f) {
			continue
		}
		if v, ok := j.FieldSrc[f]; ok {
			src[f] = v
		}
	}

	// posted_at/deadline_at only move when the board provides a value, so a
	// board that drops the field does not erase what we knew (but see dropUnquoted
	// for a deadline that is over).
	_, err = tx.ExecContext(ctx, `UPDATE jobs SET source = ?, source_id = ?, url = ?, apply_url = ?, title = ?, company = ?,
		department = ?, location_text = ?, city = ?, country = ?, remote = ?, employment_type = ?, seniority = ?,
		description_html = ?, description_text = ?,
		posted_at = CASE WHEN ? <> '' THEN ? ELSE posted_at END,
		deadline_at = CASE WHEN ? <> '' THEN ? ELSE deadline_at END,
		salary_text = CASE WHEN ? <> '' THEN ? ELSE salary_text END,
		language = ?, last_seen_at = ?, closed = 0, role_category = ?, field_src = ?
		WHERE id = ?`,
		string(j.Source), j.SourceID, j.URL, j.ApplyURL, j.Title, j.Company,
		j.Department, j.LocationText, j.City, j.Country, string(j.Remote), string(j.EmploymentType), j.Seniority,
		j.DescriptionHTML, j.DescriptionText,
		j.PostedAt, j.PostedAt, j.DeadlineAt, j.DeadlineAt,
		j.SalaryText, j.SalaryText, j.Language, seenAt, j.RoleCategory, encodeFieldSrc(src), id)
	if err == nil && j.SalaryText != "" {
		// A board that drops its pay text keeps what we knew (see the CASE above).
		err = writeSalaryFields(ctx, tx, id, j.SalaryMin, j.SalaryMax, j.SalaryCurrency, j.SalaryPeriod, j.SalaryNet)
	}
	if err == nil && gone["salary_text"] {
		err = fillSalary(ctx, tx, id) // a merged copy may still name one
	}
	if err != nil {
		return id, false, err
	}
	// The copy of a posting on another board has its own words, in turn with these.
	same := cur.source == string(j.Source) && cur.sourceID == j.SourceID
	if gone["deadline"] || gone["remote"] || gone["requirements"] || cur.et != string(j.EmploymentType) || cur.remote != string(j.Remote) || cur.city != j.City || cur.country != j.Country || cur.seniority != j.Seniority ||
		cur.role != j.RoleCategory || cur.deadline != j.DeadlineAt || same && cur.location != j.LocationText {
		if err := rejudge(ctx, tx, id); err != nil {
			return id, false, err
		}
	}
	if same && Rewritten(cur.descText, j.DescriptionText) {
		if err = markRewritten(ctx, tx, id); err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE interview_prep SET posting_changed = 1 WHERE job_id IN (SELECT job_id FROM job_merges WHERE into_id = ?)`, id)
		}
	}
	return id, false, err
}

// markRewritten marks what was made from the earlier text of a job: the score stays, as an
// old one, and a package and an interview preparation are about the old text.
func markRewritten(ctx context.Context, tx *sql.Tx, id int64) error {
	for _, q := range []string{`UPDATE jobs SET match_profile = '' WHERE id = ? AND match_status = 'ranked'`,
		`UPDATE applications SET posting_changed = 7 WHERE job_id = ?`, `UPDATE interview_prep SET posting_changed = 1 WHERE job_id = ?`} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

// Rewritten reports a posting whose text has other words now. Numbers do not count,
// and neither does a word or two: boards print the age and the views of a posting.
func Rewritten(before, after string) bool {
	if before == after || before == "" || after == "" {
		return false
	}
	words := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, w := range strings.Fields(textnorm.Key(s)) {
			if !strings.ContainsAny(w, "0123456789") {
				m[w] = true
			}
		}
		return m
	}
	old, now, n := words(before), words(after), 0
	for w := range old {
		if !now[w] {
			n++
		}
	}
	for w := range now {
		if !old[w] {
			n++
		}
	}
	return n > 3
}

// dropUnquoted clears the deadline, work mode, pay and conditions the AI read from a
// posting when the employer rewrote its text and the quoted words are gone
// ("Son başvuru: 31 Aralık" became "15 Ocak"). When the opening is published
// again as a new posting, the deadline and pay the board gave for the old one
// are over too. The fields leave src, so a value of the board or of the next
// reading takes their place.
func dropUnquoted(ctx context.Context, tx *sql.Tx, id int64, j *model.Job, src map[string]string, seenAt string) (map[string]bool, error) {
	var source, sourceID, title, text, evidence, pay, deadline, reqs string
	var known, before bool
	own := []string{j.SourceID}
	for _, p := range j.Postings {
		if p.Source == j.Source {
			own = append(own, p.SourceID)
		}
	}
	if err := tx.QueryRowContext(ctx, `SELECT source, source_id, title, description_text, COALESCE(evidence, ''), salary_text, deadline_at, COALESCE(requirements, ''),
		EXISTS (SELECT 1 FROM job_sources s WHERE s.job_id = jobs.id AND s.source = ?2 AND s.source_id IN (SELECT value FROM json_each(?3))),
		EXISTS (SELECT 1 FROM job_sources s WHERE s.job_id = jobs.id AND s.source = ?2) FROM jobs WHERE id = ?1`, id, string(j.Source), mustJSON(own)).
		Scan(&source, &sourceID, &title, &text, &evidence, &pay, &deadline, &reqs, &known, &before); err != nil {
		return nil, err
	}
	// The same board shows another posting for the opening, or a new one turned
	// up after the deadline.
	again := !known && (before || deadline != "" && deadline < seenAt)
	if !again && (model.ATS(source) != j.Source || sourceID != j.SourceID) {
		return nil, nil // the copy on another board has its own words
	}
	gone := map[string]bool{}
	if again {
		gone["deadline"] = src["deadline"] != SrcUser && (src["deadline"] != SrcCopy || deadline < seenAt) && (src["deadline"] != SrcLLM || j.DeadlineAt != "")
		gone["salary_text"] = pay != "" && src["salary_text"] != SrcLLM && src["salary_text"] != SrcCopy && j.SalaryText == ""
	}
	if !again && !j.Source.IsFeed() && j.DeadlineAt == "" && deadline != "" && deadline < seenAt && (src["deadline"] == "" || src["deadline"] == SrcCopy) {
		gone["deadline"] = true // the board took it off and still lists the posting
	}
	was, is := "", ""
	r := decodeRequirements(reqs)
	read := map[string]func(){ // conditions only the AI fills
		"class_years": func() { r.ClassYears = "" }, "gpa_min": func() { r.GPAMin = 0 },
		"graduation_window": func() { r.GraduationWindow = "" },
	}
	quoted := decodeEvidence(evidence)
	if j.DescriptionText != "" && (again || text != j.DescriptionText) && (len(quoted) > 0 || len(r.Languages) > 0 || src["deadline"] == SrcLLM || src["remote"] == SrcLLM || src["salary_text"] == SrcLLM) {
		was, is = textnorm.Key(title+"\n"+text), textnorm.Key(j.Title+"\n"+j.DescriptionText)
	}
	lost := func(quote string) bool {
		k := textnorm.Key(quote)
		return k != "" && is != "" && (again || strings.Contains(was, k)) && !strings.Contains(is, k)
	}
	kept, reworded := []model.Evidence{}, ""
	for _, e := range quoted {
		if e.Field == "languages" && lost(e.Quote) {
			reworded += " " + textnorm.Key(e.Quote)
			continue
		}
		if unset := read[e.Field]; unset != nil && src[e.Field] != SrcUser && lost(e.Quote) {
			unset()
			gone[e.Field] = true
			continue
		}
		if gone[e.Field] || (e.Field == "deadline" || e.Field == "remote") && src[e.Field] == SrcLLM && lost(e.Quote) {
			gone[e.Field] = true
			continue
		}
		kept = append(kept, e)
	}
	// Languages are a list with one quote: those the lost quote names go, and those the
	// text names no more.
	if n := len(r.Languages); is != "" && n > 0 {
		r.Languages = slices.DeleteFunc(r.Languages, func(l string) bool {
			in := func(text string) bool {
				l, _, _ := strings.Cut(l, "(")
				words, found := strings.Fields(textnorm.Key(l)), false
				for _, w := range words { // stored in Turkish, also for a posting in English
					tr, en := textnorm.LanguageNames(w, "tr"), textnorm.LanguageNames(w, "en")
					found = found || len(tr) > 0
					if slices.ContainsFunc(strings.Fields(text), func(t string) bool {
						return slices.ContainsFunc(en, func(n string) bool { return t == textnorm.Key(n) }) ||
							slices.ContainsFunc(tr, func(n string) bool { return strings.HasPrefix(t, textnorm.Key(n)) })
					}) {
						return true
					}
				}
				return !found && slices.ContainsFunc(words, func(w string) bool { return len(w) > 4 && strings.Contains(text, w) })
			}
			return reworded != "" && (in(reworded) || !in(is)) || in(was) && !in(is)
		})
		gone["languages"] = len(r.Languages) < n
	}
	if gone["salary_text"] || src["salary_text"] == SrcLLM && lost(pay) {
		gone["salary_text"] = true
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET salary_text = '' WHERE id = ?`, id); err != nil {
			return nil, err
		}
		if err := clearSalary(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	for f, g := range gone {
		if g {
			delete(src, f)
		}
	}
	conditions := gone["class_years"] || gone["gpa_min"] || gone["graduation_window"] || gone["languages"]
	if conditions {
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET requirements = ? WHERE id = ?`, mustJSON(r), id); err != nil {
			return nil, err
		}
		gone["requirements"] = true
	}
	if gone["deadline"] || gone["remote"] || conditions || reworded != "" {
		_, err := tx.ExecContext(ctx, `UPDATE jobs SET evidence = ?, deadline_at = CASE WHEN ? THEN '' ELSE deadline_at END WHERE id = ?`,
			mustJSON(kept), gone["deadline"], id)
		return gone, err
	}
	return gone, nil
}

// keepEmployerPosting puts the text and links of the employer's own posting,
// while that is online, over those of a feed copy. The copy still fills gaps.
func keepEmployerPosting(ctx context.Context, tx *sql.Tx, id int64, j *model.Job) error {
	rows, err := tx.QueryContext(ctx, `SELECT source FROM job_sources WHERE job_id = ? AND active = 1`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	own := false
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return err
		}
		own = own || !model.ATS(s).IsFeed()
	}
	if err := rows.Err(); err != nil || !own {
		return err
	}
	rows.Close()
	var c model.Job
	var source string
	if err := tx.QueryRowContext(ctx, `SELECT source, source_id, url, apply_url, title, company, department, location_text, city, country,
		remote, employment_type, description_html, description_text, salary_text, deadline_at, posted_at,
		salary_min, salary_max, salary_currency, salary_period, salary_net FROM jobs WHERE id = ?`, id).Scan(
		&source, &c.SourceID, &c.URL, &c.ApplyURL, &c.Title, &c.Company, &c.Department, &c.LocationText, &c.City, &c.Country,
		&c.Remote, &c.EmploymentType, &c.DescriptionHTML, &c.DescriptionText, &c.SalaryText, &c.DeadlineAt, &c.PostedAt,
		&c.SalaryMin, &c.SalaryMax, &c.SalaryCurrency, &c.SalaryPeriod, &c.SalaryNet); err != nil {
		return err
	}
	if model.ATS(source).IsFeed() {
		return nil // stored by an older version: the board's next fetch restores it
	}
	if len(j.Postings) == 0 {
		j.Postings = []model.Posting{{Source: j.Source, SourceID: j.SourceID, URL: j.URL, ApplyURL: j.ApplyURL}}
	}
	j.Source, j.SourceID, j.URL, j.ApplyURL, j.Title, j.Company = model.ATS(source), c.SourceID, c.URL, c.ApplyURL, c.Title, c.Company
	for _, f := range []struct {
		to   *string
		from string
	}{{&j.Department, c.Department}, {&j.LocationText, c.LocationText}, {&j.City, c.City}, {&j.Country, c.Country},
		{&j.DescriptionHTML, c.DescriptionHTML}, {&j.DescriptionText, c.DescriptionText},
		{&j.DeadlineAt, c.DeadlineAt}, {&j.PostedAt, c.PostedAt}} {
		if f.from != "" {
			*f.to = f.from
		}
	}
	if c.SalaryText != "" {
		takeSalary(j, &c)
	}
	// The value is not the feed's any more, and neither is its rank.
	if c.Remote != "" && c.Remote != model.RemoteUnknown {
		j.Remote = c.Remote
		delete(j.FieldSrc, "remote")
	}
	if c.EmploymentType != "" && c.EmploymentType != model.EmploymentUnknown {
		j.EmploymentType = c.EmploymentType
		delete(j.FieldSrc, "employment_type")
	}
	return nil
}

// salaryFeed is the entry of field_src with the feed that named the pay, which alone may
// correct it. An employer's own pay has none.
const salaryFeed = "salary_feed"

// payFrom returns the feed whose pay j brings, or "".
func payFrom(j *model.Job) string {
	if j.SalaryText == "" || !j.Source.IsFeed() {
		return ""
	}
	return string(j.Source)
}

func withPayFrom(j *model.Job) map[string]string {
	from := payFrom(j)
	if from == "" {
		return j.FieldSrc
	}
	src := map[string]string{salaryFeed: from}
	maps.Copy(src, j.FieldSrc)
	return src
}

// takeSalary gives j the pay of from: the text and the amounts read from it.
func takeSalary(j, from *model.Job) {
	j.SalaryText, j.SalaryMin, j.SalaryMax = from.SalaryText, from.SalaryMin, from.SalaryMax
	j.SalaryCurrency, j.SalaryPeriod, j.SalaryNet = from.SalaryCurrency, from.SalaryPeriod, from.SalaryNet
}

func indexJob(ctx context.Context, tx *sql.Tx, id int64, j *model.Job) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM jobs_fts WHERE rowid = ?`, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO jobs_fts(rowid, title, company, location_text, description_text) VALUES (?,?,?,(SELECT `+indexedPlace+` FROM jobs j WHERE j.id = ?),?)`,
		id, textnorm.Fold(j.Title), textnorm.Fold(j.Company), id, textnorm.Fold(j.DescriptionText))
	return err
}

// indexedPlace is the place of a job in the search index: the city filter and
// the search box must find the same jobs. The text stays beside a corrected
// city: it also names the country.
const indexedPlace = `vardiya_fold(j.location_text || ' ' || j.city)`

// indexPlace brings the place in the index up to date after a change of the city.
func indexPlace(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE jobs_fts SET location_text = `+indexedPlace+` FROM jobs j WHERE j.id = jobs_fts.rowid AND jobs_fts.rowid = ?`, id)
	return err
}

// liveAddress is an address column of job j. When its own posting has gone and
// another one, also of a merged copy, keeps the job open, it is that one's.
func liveAddress(col string) string {
	return `CASE WHEN j.closed = 1 OR EXISTS (SELECT 1 FROM job_sources o WHERE o.job_id = j.id AND o.source = j.source AND o.source_id = j.source_id AND o.active = 1)
		THEN j.` + col + ` ELSE COALESCE((SELECT s.` + col + ` FROM job_sources s WHERE s.active = 1 AND s.url <> ''
			AND (s.job_id = j.id OR s.job_id IN (SELECT job_id FROM job_merges WHERE into_id = j.id)) ORDER BY s.first_seen_at, s.rowid LIMIT 1), j.` + col + `) END`
}

// GetJob returns one job with all its postings.
func (s *Store) GetJob(ctx context.Context, id int64) (model.Job, error) {
	var j model.Job
	var src, remote, et, state string
	var closed int
	var skillsReq, skillsNice, reqs, evidence, fieldSrc, reasons string
	var stale int
	var sMin, sMax sql.NullFloat64
	var sNet sql.NullInt64
	// The job row, its postings and its flags must come from one snapshot, so
	// all three reads run in a single short transaction. Nothing else may touch
	// the database while it is open: the pool has only one connection.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return j, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT id, canonical_key, source, source_id, `+liveAddress("url")+`, `+liveAddress("apply_url")+`, title, company,
		company_slug, department, location_text, city, country, remote, employment_type, seniority,
		description_html, description_text, posted_at, deadline_at, salary_text, language,
		first_seen_at, last_seen_at, closed, user_state, notes,
		salary_min, salary_max, salary_currency, salary_period, salary_net,
		role_category, summary, COALESCE(skills_required,''), COALESCE(skills_nice,''), COALESCE(requirements,''),
		evidence, COALESCE(extracted_at,''), extraction_status, extraction_error, field_src,
		match_status, COALESCE(match_score, 0), match_pre, matched_at, COALESCE(match_reasons, ''), `+staleExpr+`, match_status <> '' AND match_profile = '', `+employerExpr+`
		FROM jobs j WHERE id = ?`, id).Scan(
		&j.ID, &j.CanonicalKey, &src, &j.SourceID, &j.URL, &j.ApplyURL, &j.Title, &j.Company,
		&j.CompanySlug, &j.Department, &j.LocationText, &j.City, &j.Country, &remote, &et, &j.Seniority,
		&j.DescriptionHTML, &j.DescriptionText, &j.PostedAt, &j.DeadlineAt, &j.SalaryText, &j.Language,
		&j.FirstSeenAt, &j.LastSeenAt, &closed, &state, &j.Notes,
		&sMin, &sMax, &j.SalaryCurrency, &j.SalaryPeriod, &sNet,
		&j.RoleCategory, &j.Summary, &skillsReq, &skillsNice, &reqs,
		&evidence, &j.ExtractedAt, &j.ExtractionStatus, &j.ExtractionError, &fieldSrc,
		&j.MatchStatus, &j.MatchScore, &j.MatchPre, &j.MatchedAt, &reasons, &stale, &j.MatchRewritten, &j.EmployerSlug)
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrNotFound
	}
	if err != nil {
		return j, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT source, source_id, url, apply_url, active FROM job_sources
		WHERE job_id = ? OR job_id IN (SELECT job_id FROM job_merges WHERE into_id = ?)
		ORDER BY active DESC, first_seen_at`, id, id)
	if err != nil {
		return j, err
	}
	j.Postings = []model.Posting{}
	for rows.Next() {
		var p model.Posting
		var ps string
		var active int
		if err := rows.Scan(&ps, &p.SourceID, &p.URL, &p.ApplyURL, &active); err != nil {
			rows.Close()
			return j, err
		}
		p.Source, p.Active = model.ATS(ps), active == 1
		j.Postings = append(j.Postings, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return j, err
	}
	rows.Close() // the transaction must be free for the flags query
	flags, err := queryJobFlags(ctx, tx, id)
	if err != nil {
		return j, err
	}
	if err := tx.Commit(); err != nil {
		return j, err
	}
	// Everything below only decodes what the transaction read; no database
	// calls happen after the commit.
	j.SkillsRequired = decodeList(skillsReq)
	j.SkillsNice = decodeList(skillsNice)
	j.Requirements = decodeRequirements(reqs)
	j.Evidence = decodeEvidence(evidence)
	j.FieldSrc = parseFieldSrc(fieldSrc)
	if sMin.Valid {
		j.SalaryMin = &sMin.Float64
		j.SalaryMax = &sMin.Float64
		if sMax.Valid {
			j.SalaryMax = &sMax.Float64
		}
	}
	if sNet.Valid {
		b := sNet.Int64 == 1
		j.SalaryNet = &b
	}
	j.MatchStale = stale == 1
	if reasons != "" {
		var mr model.MatchReasons
		if json.Unmarshal([]byte(reasons), &mr) == nil {
			for _, fs := range [][]model.FilterOutcome{mr.Filter.Failed, mr.Filter.Unknown} {
				for i := range fs { // stored in the language of the day
					fs[i].Detail = i18n.Relocalize(fs[i].Detail, "match.filter.")
				}
			}
			for i, r := range mr.Rubric {
				if at := strings.LastIndex(r.Note, "("); at >= 0 && strings.HasSuffix(r.Note, ")") {
					mr.Rubric[i].Note = r.Note[:at+1] + i18n.Relocalize(r.Note[at+1:len(r.Note)-1], "match.note.noEvidence") + ")"
				}
			}
			j.MatchReasons = &mr
		}
	}
	j.Source, j.Remote, j.EmploymentType, j.UserState, j.Closed = model.ATS(src), model.Remote(remote), model.EmploymentType(et), model.UserState(state), closed == 1
	j.Flags = flags
	return j, nil
}

// SetUserState updates the user's triage state of a job and records the
// change in the state history (see tracker.go).
func (s *Store) SetUserState(ctx context.Context, id int64, state model.UserState) error {
	if !model.ValidUserState(state) {
		return fmt.Errorf("invalid state %q", state)
	}
	return s.setStateTx(ctx, id, state, time.Now())
}

// Stats are whole-database counts, used by the fetch check tool.
type Stats struct {
	Jobs, Open, Internships, NewGrad, Turkey, Remote int
}

// Stats counts open jobs by a few interesting dimensions.
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*),
		COALESCE(SUM(closed = 0), 0),
		COALESCE(SUM(closed = 0 AND employment_type = 'internship'), 0),
		COALESCE(SUM(closed = 0 AND employment_type = 'new_grad'), 0),
		COALESCE(SUM(closed = 0 AND country = 'TR'), 0),
		COALESCE(SUM(closed = 0 AND remote = 'remote'), 0) FROM jobs`).Scan(
		&st.Jobs, &st.Open, &st.Internships, &st.NewGrad, &st.Turkey, &st.Remote)
	return st, err
}
