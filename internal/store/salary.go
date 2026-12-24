package store

import (
	"context"
	"database/sql"
)

// execer is the part of *sql.DB / *sql.Tx the salary writers need.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// salaryNetArg maps the parsed net/gross flag to its column value: NULL when
// unknown, 0 for gross, 1 for net.
func salaryNetArg(net *bool) any {
	if net == nil {
		return nil
	}
	if *net {
		return 1
	}
	return 0
}

// writeSalaryFields stores the structured salary the calling layer parsed
// from the pay text on job id. Nil min/max clear the columns, exactly like
// the old in-store parse did for unreadable text; the parse itself happens
// outside the store (internal/salary, via the caller).
func writeSalaryFields(ctx context.Context, x execer, id int64, min, max *float64, currency, period string, net *bool) error {
	_, err := x.ExecContext(ctx, `UPDATE jobs SET salary_min = ?, salary_max = ?, salary_currency = ?, salary_period = ?, salary_net = ? WHERE id = ?`,
		min, max, currency, period, salaryNetArg(net), id)
	return err
}

// clearSalary clears the structured salary columns of job id, for the paths
// that drop the pay text itself (a retitle, an unquoted LLM reading).
func clearSalary(ctx context.Context, x execer, id int64) error {
	_, err := x.ExecContext(ctx, `UPDATE jobs SET salary_min = NULL, salary_max = NULL, salary_currency = '', salary_period = '', salary_net = NULL WHERE id = ?`, id)
	return err
}

// SalaryTextRow is one job whose pay text still has no structured amount.
type SalaryTextRow struct {
	ID   int64
	Text string
}

// PendingSalaryTexts returns the jobs that have a pay text but no structured
// amount yet: the input of the startup salary backfill, which parses them
// outside the store (services.BackfillSalaries). Unreadable texts stay
// pending and are simply retried at the next start, which is cheap.
func (s *Store) PendingSalaryTexts(ctx context.Context) ([]SalaryTextRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, salary_text FROM jobs WHERE salary_text <> '' AND salary_min IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SalaryTextRow
	for rows.Next() {
		var r SalaryTextRow
		if err := rows.Scan(&r.ID, &r.Text); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SalaryValue is one parsed pay statement to store on a job.
type SalaryValue struct {
	ID       int64
	Min, Max *float64
	Currency string
	Period   string
	Net      *bool
}

// WriteSalaryValues stores parsed salaries in one transaction, so a failure
// rolls the whole backfill back. The values arrive parsed from the calling
// layer; the store only writes columns.
func (s *Store) WriteSalaryValues(ctx context.Context, vals []SalaryValue) error {
	if len(vals) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, v := range vals {
		if err := writeSalaryFields(ctx, tx, v.ID, v.Min, v.Max, v.Currency, v.Period, v.Net); err != nil {
			return err
		}
	}
	return tx.Commit()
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
