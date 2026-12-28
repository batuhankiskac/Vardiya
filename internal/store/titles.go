package store

import (
	"context"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// CorrectTitles applies read to the level and type of every job, each where no
// better source than the title is recorded. A changed job is matched again when it
// had been filtered out. Returns the number of changed jobs.
func (s *Store) CorrectTitles(ctx context.Context, read func(title, level string, et model.EmploymentType) (string, model.EmploymentType)) (int, error) {
	const src = `COALESCE(json_extract(CASE WHEN json_valid(field_src) THEN field_src END, '$.`
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id, title, seniority, employment_type, `+src+`employment_type'), '') <> '' FROM jobs
		WHERE `+src+`seniority'), '') = ''`)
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
		var known bool // the type comes from the page, the AI or the user
		if err := rows.Scan(&c.id, &title, &c.level, &c.et, &known); err != nil {
			rows.Close()
			return 0, err
		}
		level, et := read(title, c.level, c.et)
		if known {
			et = c.et
		}
		if level != c.level || et != c.et {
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
		if err := rejudge(ctx, tx, c.id); err != nil {
			return 0, err
		}
	}
	return len(changes), tx.Commit()
}
