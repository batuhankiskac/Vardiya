// Package startup holds the Go-side maintenance flows that run once at
// application start, right after store.Open. They used to live inside the
// store (BackfillSalary, BackfillRoleCategory, the legacy saved-search
// rewrite in Open); FAZ 6C moved them out because they orchestrate store data
// access with the domain packages (internal/salary, internal/roles), and the
// store must not import domain packages. Every rule decision happens here or
// in those packages, never in the store.
//
// main.go and the cmd tools call these flows at the same point in startup
// where the store methods ran before, so the startup behaviour is unchanged.
// The package stays free of the services layer (and of wails) on purpose, so
// the lightweight cmd tools can use it too.
package startup

import (
	"context"
	"encoding/json"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/salary"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// BackfillSalaries parses the pay text of jobs that have text but no
// structured amount yet and stores the amounts. Idempotent (unreadable texts
// stay pending and are retried at the next start, which is cheap); returns
// how many jobs got an amount. This is the flow the salary_again migrations
// rely on: they reset the structured columns and the next start re-parses
// every pay text with the current parser.
func BackfillSalaries(ctx context.Context, st *store.Store) (int, error) {
	rows, err := st.PendingSalaryTexts(ctx)
	if err != nil {
		return 0, err
	}
	var vals []store.SalaryValue
	for _, r := range rows {
		j := model.Job{SalaryText: r.Text}
		if salary.ApplyToJob(&j); j.SalaryMin != nil {
			vals = append(vals, store.SalaryValue{ID: r.ID, Min: j.SalaryMin, Max: j.SalaryMax, Currency: j.SalaryCurrency, Period: j.SalaryPeriod, Net: j.SalaryNet})
		}
	}
	if len(vals) == 0 {
		return 0, nil
	}
	if err := st.WriteSalaryValues(ctx, vals); err != nil {
		return 0, err
	}
	return len(vals), nil
}

// BackfillRoleCategories classifies jobs that have no category yet, or a
// value no longer in roles.All (the legacy "business", from a restored backup
// or an older build), from their titles. Idempotent; returns how many rows
// were updated. Migration 1101 resets legacy values so this picks them up.
func BackfillRoleCategories(ctx context.Context, st *store.Store) (int, error) {
	rows, err := st.RoleCategoryCandidates(ctx, roles.All)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	updates := make([]store.RoleCategoryValue, len(rows))
	for i, r := range rows {
		updates[i] = store.RoleCategoryValue{ID: r.ID, Category: roles.FromTitle(r.Title, r.Department)}
	}
	return st.WriteRoleCategories(ctx, updates)
}

// MigrateLegacySavedSearches rewrites stored filters that still name the
// legacy "business" role category (v0.8: expanded to the six office
// categories, roles.LegacyBusinessExpansion). Idempotent and cheap: only rows
// whose JSON mentions "business" are touched. It ran inside store.Open
// before FAZ 6C; callers now run it right after Open, at the same point in
// startup, because the expansion lives in Go (internal/roles) and the store
// must not import domain packages.
func MigrateLegacySavedSearches(ctx context.Context, st *store.Store) error {
	rows, err := st.SavedSearchFiltersLike(ctx, `%"business"%`)
	if err != nil {
		return err
	}
	for _, r := range rows {
		var f model.JobFilter
		if json.Unmarshal([]byte(r.Filter), &f) != nil {
			continue // corrupt rows are shown as "match all" by savedSearches
		}
		f = store.NormalizeFilter(f)
		f.RoleCategories = roles.ExpandLegacy(f.RoleCategories)
		b, err := json.Marshal(f)
		if err != nil {
			return err
		}
		if err := st.RewriteSavedSearchFilter(ctx, r.ID, string(b)); err != nil {
			return err
		}
	}
	return nil
}
