package store

import (
	"context"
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

// JobsCSV writes every job as UTF-8 CSV with an Excel-friendly BOM, a header
// row and encoding/csv quoting. Untrusted string cells are formula-safe.
// Rows are ordered by id so exports are deterministic.
func (s *Store) JobsCSV(ctx context.Context, w io.Writer) (int, error) {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, company, company_slug, source, url, apply_url,
		city, country, remote, employment_type, seniority, role_category, language,
		posted_at, deadline_at, first_seen_at, last_seen_at, closed, user_state,
		COALESCE(match_score, 0), match_status, notes
		FROM jobs ORDER BY id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	cw := csv.NewWriter(w)
	if err := cw.Write(jobCSVHeader); err != nil {
		return 0, err
	}
	n := 0
	for rows.Next() {
		var id int64
		var title, company, slug, source, url, applyURL, city, country, remote, employmentType string
		var seniority, roleCategory, language, postedAt, deadlineAt, firstSeenAt, lastSeenAt string
		var state, matchStatus, notes string
		var closed int
		var matchScore float64
		if err := rows.Scan(&id, &title, &company, &slug, &source, &url, &applyURL,
			&city, &country, &remote, &employmentType, &seniority, &roleCategory, &language,
			&postedAt, &deadlineAt, &firstSeenAt, &lastSeenAt, &closed, &state,
			&matchScore, &matchStatus, &notes); err != nil {
			return n, err
		}
		rec := []string{
			strconv.FormatInt(id, 10), csvSafe(title), csvSafe(company), csvSafe(slug), csvSafe(source), csvSafe(url), csvSafe(applyURL),
			csvSafe(city), csvSafe(country), csvSafe(remote), csvSafe(employmentType), csvSafe(seniority),
			csvSafe(roleCategory), csvSafe(language), csvSafe(postedAt), csvSafe(deadlineAt), csvSafe(firstSeenAt),
			csvSafe(lastSeenAt), strconv.FormatBool(closed == 1), csvSafe(state),
			strconv.FormatFloat(matchScore, 'f', -1, 64), csvSafe(matchStatus), csvSafe(notes),
		}
		if err := cw.Write(rec); err != nil {
			return n, err
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return n, err
	}
	cw.Flush()
	return n, cw.Error()
}
