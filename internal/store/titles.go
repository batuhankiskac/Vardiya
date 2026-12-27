package store

import (
	"context"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// CorrectTitles applies read to the level and type of every job for which no
// better source than the title is recorded. A changed job is matched again when it
// had been filtered out. Returns the number of changed jobs.
func (s *Store) CorrectTitles(ctx context.Context, read func(title, level string, et model.EmploymentType) (string, model.EmploymentType)) (int, error) {
	const src = `COALESCE(json_extract(CASE WHEN json_valid(field_src) THEN field_src END, '$.`
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id, title, seniority, employment_type FROM jobs
		WHERE `+src+`seniority'), '') = '' AND `+src+`employment_type'), '') = ''`)
	if err != nil {
		return 0, err
	}
	type change struct {
		id    int64
		level string
		et    model.EmploymentType
	}
	var changes []change
	for rows.Next() {
		var c change
		var title string
		if err := rows.Scan(&c.id, &title, &c.level, &c.et); err != nil {
			rows.Close()
			return 0, err
		}
		if level, et := read(title, c.level, c.et); level != c.level || et != c.et {
			changes = append(changes, change{c.id, level, et})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, c := range changes {
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET seniority = ?, employment_type = ? WHERE id = ?`, c.level, string(c.et), c.id); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET match_status = '', match_score = NULL, match_reasons = NULL, match_pre = 0,
			match_profile = '', match_hash = '', matched_at = '' WHERE id = ? AND match_status = 'filtered_out'`, c.id); err != nil {
			return 0, err
		}
	}
	return len(changes), tx.Commit()
}
