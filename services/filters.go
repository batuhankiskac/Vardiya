package services

import (
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/roles"
)

// expandLegacyRoles expands the legacy "business" role category of a filter
// to its v0.8 successors (roles.ExpandLegacy). It runs here, at the service
// boundary where filters enter from the UI, because the expansion is a domain
// rule and the store must not import internal/roles (FAZ 6C). The frontend
// still sends "business" (the filter panel keeps legacy-carrying jobs
// filterable), and stored views are rewritten at startup by
// startup.MigrateLegacySavedSearches, so every filter that reaches the store
// is already expanded. ExpandLegacy is idempotent and commutes with the
// store's NormalizeFilter nil-hygiene, so the stored/queried results are
// identical to when the store expanded inside buildWhere.
func expandLegacyRoles(f model.JobFilter) model.JobFilter {
	f.RoleCategories = roles.ExpandLegacy(f.RoleCategories)
	return f
}
