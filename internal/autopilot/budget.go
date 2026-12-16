package autopilot

import (
	"context"
	"database/sql"
	"time"
	_ "time/tzdata" // Windows has no zoneinfo database; the budget day must still be Istanbul's
)

// Task classes with a daily call budget.
const (
	ClassExtract = "extract"
	ClassRerank  = "rerank"
)

// Istanbul is the time zone budget days are counted in. Turkey has used a
// fixed UTC+3 since 2016, which is also the fallback if the zone database
// cannot be loaded.
var Istanbul = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Istanbul"); err == nil {
		return l
	}
	return time.FixedZone("Europe/Istanbul", 3*3600)
}()

// DayKey is the budget day (YYYY-MM-DD, Istanbul) that t falls in.
func DayKey(t time.Time) string { return t.In(Istanbul).Format("2006-01-02") }

// Budget counts reserved LLM calls per day and class in autopilot_usage.
type Budget struct {
	DB  *sql.DB
	Now func() time.Time
}

// Used returns how many calls of class were reserved on the day of t.
func (b *Budget) Used(ctx context.Context, class string, t time.Time) (int, error) {
	var n int
	err := b.DB.QueryRowContext(ctx, `SELECT used FROM autopilot_usage WHERE day = ? AND class = ?`, DayKey(t), class).Scan(&n)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return n, err
}

// Reservation is a number of calls taken from one day's budget.
type Reservation struct {
	Class   string
	Day     string
	Granted int
}

// Reserve takes up to want calls from today's budget (cap = limit) and
// returns what was granted (possibly 0). The check and the increment happen in
// one transaction.
func (b *Budget) Reserve(ctx context.Context, class string, want, limit int) (Reservation, error) {
	now := b.Now()
	r := Reservation{Class: class, Day: DayKey(now)}
	if want <= 0 {
		return r, nil
	}
	tx, err := b.DB.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	var used int
	err = tx.QueryRowContext(ctx, `SELECT used FROM autopilot_usage WHERE day = ? AND class = ?`, r.Day, class).Scan(&used)
	if err != nil && err != sql.ErrNoRows {
		return r, err
	}
	r.Granted = max(0, min(want, limit-used))
	if r.Granted == 0 {
		return r, nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO autopilot_usage(day, class, used) VALUES (?,?,?)
		ON CONFLICT(day, class) DO UPDATE SET used = used + excluded.used`, r.Day, class, r.Granted); err != nil {
		return r, err
	}
	// Keep the table small: three months of history is plenty.
	_, _ = tx.ExecContext(ctx, `DELETE FROM autopilot_usage WHERE day < ?`, DayKey(now.AddDate(0, 0, -90)))
	return r, tx.Commit()
}

// Release gives n unused calls of a reservation back to the day it was taken from.
func (b *Budget) Release(ctx context.Context, r Reservation, n int) error {
	n = min(n, r.Granted)
	if n <= 0 {
		return nil
	}
	_, err := b.DB.ExecContext(ctx, `UPDATE autopilot_usage SET used = MAX(0, used - ?) WHERE day = ? AND class = ?`, n, r.Day, r.Class)
	return err
}
