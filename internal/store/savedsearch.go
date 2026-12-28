package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// ErrSavedSearchName is returned for an empty saved-search name.
var ErrSavedSearchName = i18n.NewError("store.theViewNameCannotBe")

// NormalizeFilter makes every slice non-nil so the UI never sees null arrays
// from a filter that was stored by an older or hand-written payload. Legacy
// role categories ("business") are NOT expanded here: that expansion is a
// domain rule and happens in the calling layer (services expands filters at
// every entry point and rewrites stored views at startup, FAZ 6C).
func NormalizeFilter(f model.JobFilter) model.JobFilter {
	if f.Types == nil {
		f.Types = []model.EmploymentType{}
	}
	if f.Remote == nil {
		f.Remote = []model.Remote{}
	}
	if f.Cities == nil {
		f.Cities = []string{}
	}
	if f.Countries == nil {
		f.Countries = []string{}
	}
	if f.Companies == nil {
		f.Companies = []string{}
	}
	if f.Sources == nil {
		f.Sources = []model.ATS{}
	}
	if f.States == nil {
		f.States = []model.UserState{}
	}
	if f.RoleCategories == nil {
		f.RoleCategories = []string{}
	}
	if f.Seniority == nil {
		f.Seniority = []string{}
	}
	return f
}

// SavedSearchFilterRow is one stored view's raw filter JSON, for the startup
// legacy rewrite (startup.MigrateLegacySavedSearches).
type SavedSearchFilterRow struct {
	ID     int64
	Filter string
}

// SavedSearchFiltersLike returns the id and raw filter JSON of every saved
// search whose stored filter matches the LIKE pattern. Pattern choice is the
// caller's; the store only reads rows.
func (s *Store) SavedSearchFiltersLike(ctx context.Context, pattern string) ([]SavedSearchFilterRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, filter FROM saved_searches WHERE filter LIKE ?`, pattern)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SavedSearchFilterRow
	for rows.Next() {
		var r SavedSearchFilterRow
		if err := rows.Scan(&r.ID, &r.Filter); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RewriteSavedSearchFilter replaces the raw filter JSON of a saved search
// without touching its name or viewed marks. Used by the startup legacy
// rewrite, which marshals the expanded filter itself.
func (s *Store) RewriteSavedSearchFilter(ctx context.Context, id int64, raw string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE saved_searches SET filter = ? WHERE id = ?`, raw, id)
	return err
}

// CreateSavedSearch stores a filter under a name. The view starts as "viewed
// now", so it opens with no "new" badge.
func (s *Store) CreateSavedSearch(ctx context.Context, name string, f model.JobFilter) (model.SavedSearch, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return model.SavedSearch{}, ErrSavedSearchName
	}
	b, err := json.Marshal(NormalizeFilter(f))
	if err != nil {
		return model.SavedSearch{}, err
	}
	now := model.FormatTime(time.Now())
	res, err := s.db.ExecContext(ctx, `INSERT INTO saved_searches(name, filter, created_at, last_viewed_at, last_viewed_id, sort)
		VALUES (?, ?, ?, ?, (SELECT COALESCE(MAX(id), 0) FROM jobs), COALESCE((SELECT MAX(sort) + 1 FROM saved_searches), 0))`, name, string(b), now, now)
	if err != nil {
		return model.SavedSearch{}, err
	}
	id, _ := res.LastInsertId()
	if err := s.MarkSavedSearchViewed(ctx, id); err != nil {
		return model.SavedSearch{}, err
	}
	return s.SavedSearch(ctx, id)
}

// SavedSearch returns one saved search with live counts.
func (s *Store) SavedSearch(ctx context.Context, id int64) (model.SavedSearch, error) {
	list, err := s.savedSearches(ctx, id)
	if err != nil {
		return model.SavedSearch{}, err
	}
	if len(list) == 0 {
		return model.SavedSearch{}, sql.ErrNoRows
	}
	return list[0], nil
}

// ListSavedSearches returns all saved searches in display order with their
// live counts.
func (s *Store) ListSavedSearches(ctx context.Context) ([]model.SavedSearch, error) {
	return s.savedSearches(ctx, 0)
}

func (s *Store) savedSearches(ctx context.Context, onlyID int64) ([]model.SavedSearch, error) {
	// The searches and their counts are one logical read; run everything in a
	// single short transaction so a concurrent commit cannot tear them apart.
	// Nothing else may touch the database while it is open: the pool has only
	// one connection.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	q := `SELECT id, name, filter, created_at, last_viewed_at, last_viewed_id, viewed_ids FROM saved_searches`
	var args []any
	if onlyID != 0 {
		q += ` WHERE id = ?`
		args = append(args, onlyID)
	}
	rows, err := tx.QueryContext(ctx, q+` ORDER BY sort, id`, args...)
	if err != nil {
		return nil, err
	}
	out := []model.SavedSearch{}
	var viewedID []int64
	var viewedIDs []string
	for rows.Next() {
		var ss model.SavedSearch
		var raw string
		var last int64
		var ids string
		if err := rows.Scan(&ss.ID, &ss.Name, &raw, &ss.CreatedAt, &ss.LastViewedAt, &last, &ids); err != nil {
			rows.Close()
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &ss.Filter); err != nil {
			// A corrupt filter should not hide the other views; show it as "match all".
			ss.Filter = model.JobFilter{HideClosed: true, HideStale: true}
		}
		ss.Filter = NormalizeFilter(ss.Filter)
		out = append(out, ss)
		viewedID, viewedIDs = append(viewedID, last), append(viewedIDs, ids)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Counts run after the rows are closed: the transaction holds the pool's
	// single connection.
	for i := range out {
		where, wargs := buildWhere(s.withHome(out[i].Filter), dimNone)
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs j WHERE `+where, wargs...).Scan(&out[i].Total); err != nil {
			return nil, err
		}
		if viewedIDs[i] != "" {
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs j WHERE `+where+` AND j.id NOT IN (SELECT value FROM json_each(?))`,
				append(wargs, viewedIDs[i])...).Scan(&out[i].New); err != nil {
				return nil, err
			}
			continue
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs j WHERE `+where+` AND CASE WHEN ? >= 0 THEN j.id > ? ELSE j.first_seen_at > ? END`,
			append(wargs, viewedID[i], viewedID[i], out[i].LastViewedAt)...).Scan(&out[i].New); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

// RenameSavedSearch changes the name of a saved search.
func (s *Store) RenameSavedSearch(ctx context.Context, id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrSavedSearchName
	}
	return s.execOne(ctx, `UPDATE saved_searches SET name = ? WHERE id = ?`, name, id)
}

// UpdateSavedSearchFilter replaces the filter of a saved search ("güncelle").
// It also marks the view as viewed: the user is looking at that result set.
func (s *Store) UpdateSavedSearchFilter(ctx context.Context, id int64, f model.JobFilter) error {
	b, err := json.Marshal(NormalizeFilter(f))
	if err != nil {
		return err
	}
	if err := s.execOne(ctx, `UPDATE saved_searches SET filter = ? WHERE id = ?`, string(b), id); err != nil {
		return err
	}
	return s.MarkSavedSearchViewed(ctx, id)
}

// MarkSavedSearchViewed resets the "new" badge of a saved search. A view with a lowest
// score also keeps which jobs were in it: one that was collected before gets its score,
// and enters the view, later.
func (s *Store) MarkSavedSearchViewed(ctx context.Context, id int64) error {
	var raw string
	if err := s.db.QueryRowContext(ctx, `SELECT filter FROM saved_searches WHERE id = ?`, id).Scan(&raw); err != nil {
		return err
	}
	ids, args := `''`, []any{model.FormatTime(time.Now())}
	var f model.JobFilter
	if json.Unmarshal([]byte(raw), &f) == nil && f.MinScore > 0 {
		where, wargs := buildWhere(s.withHome(NormalizeFilter(f)), dimNone)
		ids = `(SELECT json_group_array(j.id) FROM jobs j WHERE ` + where + `)`
		args = append(args, wargs...)
	}
	return s.execOne(ctx, `UPDATE saved_searches SET last_viewed_at = ?, last_viewed_id = (SELECT COALESCE(MAX(id), 0) FROM jobs), viewed_ids = `+ids+` WHERE id = ?`, append(args, id)...)
}

// DeleteSavedSearch removes a saved search.
func (s *Store) DeleteSavedSearch(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM saved_searches WHERE id = ?`, id)
	return err
}

func (s *Store) execOne(ctx context.Context, q string, args ...any) error {
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// markSavedSearchViewedAt is the test hook for deterministic timestamps.
func (s *Store) markSavedSearchViewedAt(ctx context.Context, id int64, at string) error {
	return s.execOne(ctx, `UPDATE saved_searches SET last_viewed_at = ?, last_viewed_id = -1, viewed_ids = '' WHERE id = ?`, at, id)
}

// KnownSchemaVersion is the highest migration this build knows. Backups from
// a newer build are refused on import.
func KnownSchemaVersion() int {
	migs, err := loadMigrations()
	if err != nil || len(migs) == 0 {
		return 0
	}
	return migs[len(migs)-1].version
}
