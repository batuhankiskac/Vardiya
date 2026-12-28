package store

import (
	"context"
	"database/sql"
	"encoding/csv"
	"io"
	"strconv"
)

// jobCSVHeader is the stable export contract of "İlanları CSV olarak dışa aktar".
var jobCSVHeader = []string{
	"id", "title", "company", "company_slug", "source", "url", "apply_url",
	"city", "country", "remote", "employment_type", "seniority",
	"role_category", "language", "posted_at", "deadline_at", "first_seen_at",
	"last_seen_at", "closed", "user_state", "match_score", "match_status", "notes",
}

// csvSafe neutralizes a string cell that a spreadsheet app could interpret as
// a formula. Numeric columns are formatted separately and never pass here.
func csvSafe(v string) string {
	if v == "" {
		return v
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	}
	return v
}

// csvBatchSize bounds how many export rows are held in memory at once.
const csvBatchSize = 500

// JobsCSV writes every job (a merged copy is shown through the job it was
// merged into) as UTF-8 CSV with an Excel-friendly BOM, a header
// row and encoding/csv quoting. Untrusted string cells are formula-safe.
// Rows are ordered by id so exports are deterministic.
//
// The pool has a single connection (SetMaxOpenConns(1)), so the export reads
// one batch of rows into memory, closes the rows and only then writes the
// batch out: a slow consumer must never hold the database hostage mid-export.
func (s *Store) JobsCSV(ctx context.Context, w io.Writer) (int, error) {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return 0, err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(jobCSVHeader); err != nil {
		return 0, err
	}
	n := 0
	var after int64
	for {
		recs, lastID, err := s.jobsCSVBatch(ctx, after)
		if err != nil {
			return n, err
		}
		if len(recs) == 0 {
			break
		}
		for _, rec := range recs {
			if err := cw.Write(rec); err != nil {
				return n, err
			}
			n++
		}
		after = lastID
		cw.Flush()
		if err := cw.Error(); err != nil {
			return n, err
		}
	}
	cw.Flush()
	return n, cw.Error()
}

// jobsCSVBatch reads up to csvBatchSize job rows with id > after, ordered by
// id, into memory and closes the rows before returning, so the caller writes
// them out without holding the pool's single connection.
func (s *Store) jobsCSVBatch(ctx context.Context, after int64) (recs [][]string, lastID int64, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, company, company_slug, source, `+liveAddress("url")+`, `+liveAddress("apply_url")+`,
		city, country, remote, employment_type, seniority, role_category, language,
		posted_at, COALESCE(NULLIF((SELECT t.deadline_at FROM job_tracking t WHERE t.job_id = j.id), ''), deadline_at),
		first_seen_at, last_seen_at, closed, user_state, CASE WHEN match_status NOT IN ('filtered_out', 'prefiltered') THEN match_score END, match_status, notes
		FROM jobs j WHERE id > ? AND id NOT IN (SELECT job_id FROM job_merges) ORDER BY id LIMIT ?`, after, csvBatchSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var title, company, slug, source, url, applyURL, city, country, remote, employmentType string
		var seniority, roleCategory, language, postedAt, deadlineAt, firstSeenAt, lastSeenAt string
		var state, matchStatus, notes string
		var closed int
		var matchScore sql.NullFloat64
		if err := rows.Scan(&id, &title, &company, &slug, &source, &url, &applyURL,
			&city, &country, &remote, &employmentType, &seniority, &roleCategory, &language,
			&postedAt, &deadlineAt, &firstSeenAt, &lastSeenAt, &closed, &state,
			&matchScore, &matchStatus, &notes); err != nil {
			return nil, 0, err
		}
		score := "" // never scored: 0 would be the worst match
		if matchScore.Valid {
			score = strconv.FormatFloat(matchScore.Float64, 'f', -1, 64)
		}
		recs = append(recs, []string{
			strconv.FormatInt(id, 10), csvSafe(title), csvSafe(company), csvSafe(slug), csvSafe(source), csvSafe(url), csvSafe(applyURL),
			csvSafe(city), csvSafe(country), csvSafe(remote), csvSafe(employmentType), csvSafe(seniority),
			csvSafe(roleCategory), csvSafe(language), csvSafe(postedAt), csvSafe(deadlineAt), csvSafe(firstSeenAt),
			csvSafe(lastSeenAt), strconv.FormatBool(closed == 1), csvSafe(state),
			score, csvSafe(matchStatus), csvSafe(notes),
		})
		lastID = id
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return recs, lastID, nil
}
