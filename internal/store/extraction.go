package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

func decodeList(s string) []string {
	out := []string{}
	if s != "" {
		_ = json.Unmarshal([]byte(s), &out)
	}
	if out == nil {
		out = []string{}
	}
	return out
}

func decodeRequirements(s string) model.Requirements {
	r := model.Requirements{}
	if s != "" {
		_ = json.Unmarshal([]byte(s), &r)
	}
	if r.Languages == nil {
		r.Languages = []string{}
	}
	if r.Other == nil {
		r.Other = []string{}
	}
	return r
}

func decodeEvidence(s string) []model.Evidence {
	out := []model.Evidence{}
	if s != "" {
		_ = json.Unmarshal([]byte(s), &out)
	}
	if out == nil {
		out = []model.Evidence{}
	}
	return out
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// Patch is the outcome of one extraction, already validated. Empty strings,
// "unknown" and zero values mean "the posting does not say" and never
// overwrite anything.
type Patch struct {
	EmploymentType model.EmploymentType
	Remote         model.Remote
	City           string
	Country        string // ISO-2
	DeadlineAt     string // model.TimeFormat
	Language       string
	RoleCategory   string
	Seniority      string
	SkillsRequired []string
	SkillsNice     []string
	Requirements   model.Requirements
	Summary        string
	Evidence       []model.Evidence
	// SalaryText is a verbatim pay statement the posting made that the board
	// data lacked; it is only used when the job has no salary_text yet.
	SalaryText string
	// Structured salary parsed from SalaryText by the calling layer
	// (internal/pipeline runs internal/salary.Parse and only accepts texts it
	// can read). The store writes these columns as given; nil/"" means the
	// text states no readable amount and clears them, as the old in-store
	// parse did. MergeExtraction copies them together with SalaryText.
	SalaryMin      *float64
	SalaryMax      *float64
	SalaryCurrency string
	SalaryPeriod   string
	SalaryNet      *bool
}

// rank orders field sources; a patch from "llm" may only replace values
// whose source ranks lower. Board/heuristic values have rank 1.
func rank(src string) int {
	switch src {
	case SrcUser:
		return 4
	case SrcJSONLD:
		return 3
	case SrcLLM:
		return 2
	}
	return 1
}

// MergeExtraction applies p to job j (pure function, no I/O) following the
// merge rules, and returns the new field values plus the new provenance map:
//
//   - values the LLM left unknown never overwrite anything;
//   - user and jsonld values are never replaced;
//   - remote, city, country, deadline and language are only filled when the
//     current value is empty/unknown (board data is usually structured);
//   - employment_type, seniority and role_category come from title
//     heuristics on the board side, so an LLM value replaces them unless the
//     field was decided by the user or structured data;
//   - skills, requirements, summary and evidence are the LLM's own outputs
//     and are replaced wholesale on re-extraction (they have no user editor).
func MergeExtraction(j model.Job, p Patch) (model.Job, map[string]string) {
	src := map[string]string{}
	for k, v := range j.FieldSrc {
		src[k] = v
	}
	can := func(field string, overridesBoard bool, currentEmpty bool) bool {
		if rank(src[field]) >= rank(SrcJSONLD) {
			return false
		}
		if src[field] == SrcLLM {
			return true // re-extraction may refine its own earlier answer
		}
		return overridesBoard || currentEmpty
	}
	if p.EmploymentType != "" && p.EmploymentType != model.EmploymentUnknown &&
		can("employment_type", true, j.EmploymentType == "" || j.EmploymentType == model.EmploymentUnknown) {
		j.EmploymentType, src["employment_type"] = p.EmploymentType, SrcLLM
	}
	if p.Remote != "" && p.Remote != model.RemoteUnknown &&
		can("remote", false, j.Remote == "" || j.Remote == model.RemoteUnknown) {
		j.Remote, src["remote"] = p.Remote, SrcLLM
	}
	if p.City != "" && can("city", false, j.City == "") {
		j.City, src["city"] = p.City, SrcLLM
	}
	if p.Country != "" && can("country", false, j.Country == "") {
		j.Country, src["country"] = p.Country, SrcLLM
	}
	if p.DeadlineAt != "" && can("deadline", false, j.DeadlineAt == "" || src["deadline"] == SrcCopy) {
		j.DeadlineAt, src["deadline"] = p.DeadlineAt, SrcLLM
	}
	if (p.Language == "tr" || p.Language == "en") && can("language", false, j.Language == "" || j.Language == "other") {
		j.Language, src["language"] = p.Language, SrcLLM
	}
	// RoleCategory arrives validated: the pipeline checks roles.Valid before
	// building the patch (FAZ 6C — the store must not import domain packages),
	// so an empty value is the only "not said" marker left to honor here.
	if p.RoleCategory != "" && can("role_category", true, j.RoleCategory == "") {
		j.RoleCategory, src["role_category"] = p.RoleCategory, SrcLLM
	}
	if p.Seniority != "" && p.Seniority != "unknown" && can("seniority", true, j.Seniority == "") {
		j.Seniority, src["seniority"] = p.Seniority, SrcLLM
	}
	if p.SalaryText != "" && can("salary_text", false, j.SalaryText == "" || src["salary_text"] == SrcCopy) {
		j.SalaryText, src["salary_text"] = p.SalaryText, SrcLLM
		j.SalaryMin, j.SalaryMax = p.SalaryMin, p.SalaryMax
		j.SalaryCurrency, j.SalaryPeriod, j.SalaryNet = p.SalaryCurrency, p.SalaryPeriod, p.SalaryNet
	}
	j.SkillsRequired = nonNil(p.SkillsRequired)
	j.SkillsNice = nonNil(p.SkillsNice)
	old := j.Requirements
	j.Requirements = p.Requirements
	// Requirement fields the user pinned by hand survive re-extraction.
	if src["class_years"] == SrcUser {
		j.Requirements.ClassYears = old.ClassYears
	}
	if src["graduation_window"] == SrcUser {
		j.Requirements.GraduationWindow = old.GraduationWindow
	}
	if src["gpa_min"] == SrcUser {
		j.Requirements.GPAMin = old.GPAMin
	}
	if j.Requirements.Languages == nil {
		j.Requirements.Languages = []string{}
	}
	if j.Requirements.Other == nil {
		j.Requirements.Other = []string{}
	}
	j.Summary = p.Summary
	j.Evidence = p.Evidence
	if j.Evidence == nil {
		j.Evidence = []model.Evidence{}
	}
	return j, src
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// ApplyExtraction merges p into the stored job inside one transaction (so a
// concurrent board refresh cannot interleave) and marks extraction done.
func (s *Store) ApplyExtraction(ctx context.Context, id int64, p Patch, at string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var j model.Job
	var et, remote, src, reqs string
	err = tx.QueryRowContext(ctx, `SELECT employment_type, remote, city, country, seniority, language, role_category,
		deadline_at, field_src, COALESCE(requirements, ''), salary_text FROM jobs WHERE id = ?`, id).Scan(
		&et, &remote, &j.City, &j.Country, &j.Seniority, &j.Language, &j.RoleCategory, &j.DeadlineAt, &src, &reqs, &j.SalaryText)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	j.EmploymentType, j.Remote, j.FieldSrc = model.EmploymentType(et), model.Remote(remote), parseFieldSrc(src)
	j.Requirements = decodeRequirements(reqs)
	nj, nsrc := MergeExtraction(j, p)
	if nj.SalaryText != j.SalaryText {
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET salary_text = ? WHERE id = ?`, nj.SalaryText, id); err != nil {
			return err
		}
		// The structured columns arrive parsed with the patch (the pipeline
		// only accepts pay text the parser can read); nil fields clear, as
		// the old in-store parse did for unreadable text.
		if err := writeSalaryFields(ctx, tx, id, nj.SalaryMin, nj.SalaryMax, nj.SalaryCurrency, nj.SalaryPeriod, nj.SalaryNet); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE jobs SET employment_type = ?, remote = ?, city = ?, country = ?, seniority = ?,
		language = ?, role_category = ?, deadline_at = ?, field_src = ?, skills_required = ?, skills_nice = ?,
		requirements = ?, summary = ?, evidence = ?, extracted_at = ?, extraction_status = 'done', extraction_error = '', extraction_provider_failed = 0
		WHERE id = ?`,
		string(nj.EmploymentType), string(nj.Remote), nj.City, nj.Country, nj.Seniority, nj.Language, nj.RoleCategory,
		nj.DeadlineAt, encodeFieldSrc(nsrc), mustJSON(nj.SkillsRequired), mustJSON(nj.SkillsNice),
		mustJSON(nj.Requirements), nj.Summary, mustJSON(nj.Evidence), at, id)
	if err != nil {
		return err
	}
	if err := indexPlace(ctx, tx, id); err != nil {
		return err
	}
	if nj.EmploymentType != j.EmploymentType || nj.Remote != j.Remote || nj.City != j.City || nj.Country != j.Country || nj.Seniority != j.Seniority ||
		nj.RoleCategory != j.RoleCategory || nj.DeadlineAt != j.DeadlineAt || mustJSON(nj.Requirements) != mustJSON(j.Requirements) {
		if err := rejudge(ctx, tx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetExtractionStatus updates the badge state ("queued", "failed", ...).
// A job read before keeps its data, so a failure to read it again leaves it done.
func (s *Store) SetExtractionStatus(ctx context.Context, id int64, status, errMsg string) error {
	if status == model.ExtractionFailed {
		if done, err := s.keepExtracted(ctx, id); done || err != nil {
			return err
		}
	}
	_, err := s.db.ExecContext(ctx, `UPDATE jobs SET extraction_status = ?, extraction_error = ?, extraction_provider_failed = 0 WHERE id = ?`, status, errMsg, id)
	return err
}

// keepExtracted marks a job that has extracted data as done.
func (s *Store) keepExtracted(ctx context.Context, id int64) (bool, error) {
	r, err := s.db.ExecContext(ctx, `UPDATE jobs SET extraction_status = 'done', extraction_error = '', extraction_provider_failed = 0
		WHERE id = ? AND COALESCE(extracted_at, '') <> ''`, id)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

// MarkExtractionQueued sets the queued status while the queue item still
// waits: a worker may have taken it, or finished it, already.
func (s *Store) MarkExtractionQueued(ctx context.Context, id int64, key string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE jobs SET extraction_status = ?
		WHERE id = ? AND EXISTS (SELECT 1 FROM job_queue WHERE kind = '`+KindExtract+`' AND key = ? AND state = '`+QueuePending+`')`, model.ExtractionQueued, id, key)
	return err
}

// Values of jobs.extraction_provider_failed.
const (
	ProviderRejected = 1 // no provider or key, or the key was refused: nothing was spent
	ProviderDown     = 2
)

// SetExtractionProviderFailed marks a failed extraction as the provider's
// fault, so the autopilot asks again later.
func (s *Store) SetExtractionProviderFailed(ctx context.Context, id int64, errMsg string, code int) error {
	if done, err := s.keepExtracted(ctx, id); done || err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE jobs SET extraction_status = 'failed', extraction_error = ?, extraction_provider_failed = ? WHERE id = ?`, errMsg, code, id)
	return err
}

// ExtractionProviderFailed returns the mark set by SetExtractionProviderFailed.
func (s *Store) ExtractionProviderFailed(ctx context.Context, id int64) int {
	var code int
	_ = s.db.QueryRowContext(ctx, `SELECT extraction_provider_failed FROM jobs WHERE id = ? AND extraction_status = 'failed'`, id).Scan(&code)
	return code
}

// SetUserField records a user edit of a decidable field, locking it against
// later extractions and board refreshes. Used by manual corrections.
func (s *Store) SetUserField(ctx context.Context, id int64, field, value string) error {
	if field == "class_years" || field == "graduation_window" || field == "gpa_min" {
		return s.setUserRequirement(ctx, id, field, value)
	}
	col := map[string]string{
		"employment_type": "employment_type", "remote": "remote", "city": "city", "country": "country",
		"seniority": "seniority", "language": "language", "role_category": "role_category", "deadline": "deadline_at",
	}[field]
	if col == "" {
		return fmt.Errorf("field %q is not editable", field)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var src string
	if err := tx.QueryRowContext(ctx, `SELECT field_src FROM jobs WHERE id = ?`, id).Scan(&src); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	m := parseFieldSrc(src)
	m[field] = SrcUser
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET `+col+` = ?, field_src = ? WHERE id = ?`, value, encodeFieldSrc(m), id); err != nil {
		return err
	}
	if field == "city" {
		if err := indexPlace(ctx, tx, id); err != nil {
			return err
		}
	}
	if err := rejudge(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ExtractionInput is what the pipeline needs to build a prompt.
type ExtractionInput struct {
	ID           int64
	Title        string
	Company      string
	LocationText string
	Source       model.ATS
	Description  string
	DeadlineAt   string
	Structured   map[string]string // field -> value known from JSON-LD
}

// ExtractionInputFor loads the minimal job data for extraction.
func (s *Store) ExtractionInputFor(ctx context.Context, id int64) (ExtractionInput, error) {
	var in ExtractionInput
	var src, fs string
	var et, city, country string
	err := s.db.QueryRowContext(ctx, `SELECT id, title, company, location_text, source, description_text, deadline_at,
		employment_type, city, country, field_src FROM jobs WHERE id = ?`, id).Scan(
		&in.ID, &in.Title, &in.Company, &in.LocationText, &src, &in.Description, &in.DeadlineAt, &et, &city, &country, &fs)
	if errors.Is(err, sql.ErrNoRows) {
		return in, ErrNotFound
	}
	in.Source = model.ATS(src)
	in.Structured = map[string]string{}
	fsm := parseFieldSrc(fs)
	for field, v := range map[string]string{"employment_type": et, "city": city, "country": country, "deadline": in.DeadlineAt} {
		if fsm[field] == SrcJSONLD && v != "" {
			in.Structured[field] = v
		}
	}
	return in, err
}

// ExtractionTargets returns ids of jobs matching f that still need
// extraction (not done / not queued), or all matches when force is set.
// Closed and hidden jobs are skipped unless the filter asks for them.
func (s *Store) ExtractionTargets(ctx context.Context, f model.JobFilter, force bool, limit int) ([]int64, error) {
	where, args := buildWhere(s.withHome(f), dimNone)
	q := `SELECT j.id FROM jobs j WHERE ` + where
	if !force {
		q += ` AND j.extraction_status NOT IN ('done','queued')`
	}
	q += ` ORDER BY ` + orderBy(f.Sort)
	if limit > 0 {
		q += fmt.Sprintf(` LIMIT %d`, limit)
	}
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

// RoleBackfillRow is one job whose role category needs a fresh guess: pure
// column data for the startup backfill (services.BackfillRoleCategories),
// which runs the title rules outside the store.
type RoleBackfillRow struct {
	ID         int64
	Title      string
	Department string
}

// RoleCategoryCandidates returns the jobs that have no category yet, or a
// value no longer in valid (the legacy "business", from a restored backup or
// an older build). valid is the caller's closed category list (roles.All);
// which titles map to which category is the caller's rule, not the store's.
func (s *Store) RoleCategoryCandidates(ctx context.Context, valid []string) ([]RoleBackfillRow, error) {
	ph := make([]string, len(valid))
	args := make([]any, len(valid))
	for i, c := range valid {
		ph[i], args[i] = "?", c
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, department FROM jobs
		WHERE role_category = '' OR role_category NOT IN (`+strings.Join(ph, ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RoleBackfillRow
	for rows.Next() {
		var r RoleBackfillRow
		if err := rows.Scan(&r.ID, &r.Title, &r.Department); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RoleCategoryValue is one classified job to store.
type RoleCategoryValue struct {
	ID       int64
	Category string
}

// WriteRoleCategories stores the given role categories in one transaction and
// returns how many rows were updated. The categories arrive classified from
// the calling layer (roles.FromTitle); the store only writes columns.
func (s *Store) WriteRoleCategories(ctx context.Context, updates []RoleCategoryValue) (int, error) {
	if len(updates) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for _, u := range updates {
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET role_category = ? WHERE id = ?`, u.Category, u.ID); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(updates), nil
}

// maxProviderRetries bounds how many jobs an earlier failure of the provider left unread
// are asked for again at once: it may still be down.
const maxProviderRetries = 20

// ExtractionTargetsSince returns open, not-yet-extracted jobs first seen at
// or after since (a model.TimeFormat string): the "auto-extract new jobs"
// toggle uses it after a collection run. Some that only the provider failed follow.
func (s *Store) ExtractionTargetsSince(ctx context.Context, since string, limit int) ([]int64, error) {
	const open = `SELECT id, first_seen_at, extraction_status = 'failed' AS again FROM jobs WHERE closed = 0 AND user_state <> 'hidden'
		AND first_seen_at >= ?1 AND id NOT IN (SELECT job_id FROM job_merges) AND `
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM (SELECT * FROM (`+open+`extraction_status = '')
		UNION ALL SELECT * FROM (`+open+`extraction_status = 'failed' AND extraction_provider_failed <> 0 ORDER BY first_seen_at DESC, id DESC LIMIT ?3))
		ORDER BY again, first_seen_at DESC, id DESC LIMIT ?2`, since, limit, maxProviderRetries)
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

// setUserRequirement pins one requirement field (class_years,
// graduation_window, gpa_min) inside the requirements JSON. An empty value
// clears it but keeps the pin, so a later extraction cannot bring a wrong
// value back.
func (s *Store) setUserRequirement(ctx context.Context, id int64, field, value string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var src, reqs string
	if err := tx.QueryRowContext(ctx, `SELECT field_src, COALESCE(requirements, '') FROM jobs WHERE id = ?`, id).Scan(&src, &reqs); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	r := decodeRequirements(reqs)
	switch field {
	case "class_years":
		r.ClassYears = strings.TrimSpace(value)
	case "graduation_window":
		r.GraduationWindow = strings.TrimSpace(value)
	case "gpa_min":
		v := strings.TrimSpace(strings.ReplaceAll(value, ",", "."))
		if v == "" {
			r.GPAMin = 0
		} else {
			g, err := strconv.ParseFloat(v, 64)
			if err != nil || g < 0 || g > 100 {
				return i18n.NewError("store.invalidGpa", value)
			}
			r.GPAMin = g
		}
	}
	m := parseFieldSrc(src)
	m[field] = SrcUser
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET requirements = ?, field_src = ? WHERE id = ?`, mustJSON(r), encodeFieldSrc(m), id); err != nil {
		return err
	}
	if err := rejudge(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}
