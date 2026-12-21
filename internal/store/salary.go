package store

import (
	"context"
	"database/sql"

	"github.com/batuhankiskac/vardiya/internal/salary"
)

// execer is the part of *sql.DB / *sql.Tx the salary writers need.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// writeSalary stores the structured salary parsed from text on job id, or
// clears the structured columns when the text cannot be read. Returns whether
// an amount was stored.
func writeSalary(ctx context.Context, x execer, id int64, text string) (bool, error) {
	r, ok := salary.Parse(text)
	if !ok {
		_, err := x.ExecContext(ctx, `UPDATE jobs SET salary_min = NULL, salary_max = NULL, salary_currency = '', salary_period = '', salary_net = NULL WHERE id = ?`, id)
		return false, err
	}
	var net any
	if r.Net != nil {
		net = 0
		if *r.Net {
			net = 1
		}
	}
	_, err := x.ExecContext(ctx, `UPDATE jobs SET salary_min = ?, salary_max = ?, salary_currency = ?, salary_period = ?, salary_net = ? WHERE id = ?`,
		r.Min, r.Max, r.Currency, r.Period, net, id)
	return true, err
}

// BackfillSalary parses salary_text of jobs that have text but no structured
// amount yet. Idempotent (unreadable texts are simply retried, which is
// cheap); returns how many jobs got an amount.
func (s *Store) BackfillSalary(ctx context.Context) (int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, salary_text FROM jobs WHERE salary_text <> '' AND salary_min IS NULL`)
	if err != nil {
		return 0, err
	}
	type row struct {
		id   int64
		text string
	}
	var todo []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.text); err != nil {
			rows.Close()
			return 0, err
		}
		todo = append(todo, r)
	}
	rows.Close()
	if len(todo) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n := 0
	for _, r := range todo {
		if _, ok := salary.Parse(r.text); !ok {
			continue
		}
		if _, err := writeSalary(ctx, tx, r.id, r.text); err != nil {
			return 0, err
		}
		n++
	}
	return n, tx.Commit()
}

// SalaryRow is one job with a parsed salary, plus what the insights need to
// scope and list it.
type SalaryRow struct {
	ID       int64
	Title    string
	Company  string
	City     string
	Role     string
	Remote   string
	Min, Max float64
	Currency string
	Period   string
	Net      *bool
	Text     string
}

// SalaryRows loads every job that has a parsed salary, keyed by job id.
func (s *Store) SalaryRows(ctx context.Context) (map[int64]SalaryRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, company, city, role_category, remote, salary_min, COALESCE(salary_max, salary_min),
		salary_currency, salary_period, salary_net, salary_text FROM jobs WHERE salary_min IS NOT NULL AND id NOT IN (SELECT job_id FROM job_merges)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]SalaryRow{}
	for rows.Next() {
		var r SalaryRow
		var net sql.NullInt64
		if err := rows.Scan(&r.ID, &r.Title, &r.Company, &r.City, &r.Role, &r.Remote, &r.Min, &r.Max, &r.Currency, &r.Period, &net, &r.Text); err != nil {
			return nil, err
		}
		if net.Valid {
			b := net.Int64 == 1
			r.Net = &b
		}
		out[r.ID] = r
	}
	return out, rows.Err()
}
