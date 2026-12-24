package services

import (
	"context"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// SavedSearchService serves the saved inbox views shown in the left nav.
type SavedSearchService struct {
	store *store.Store
}

// NewSavedSearchService binds the service to a store.
func NewSavedSearchService(st *store.Store) *SavedSearchService {
	return &SavedSearchService{store: st}
}

// List returns every saved search with live total and "new since last viewed" counts.
func (s *SavedSearchService) List(ctx context.Context) ([]model.SavedSearch, error) {
	return s.store.ListSavedSearches(ctx)
}

// Create saves the filter under a name. The view starts as viewed.
func (s *SavedSearchService) Create(ctx context.Context, name string, filter model.JobFilter) (model.SavedSearch, error) {
	return s.store.CreateSavedSearch(ctx, name, expandLegacyRoles(filter))
}

// Rename changes a view's name.
func (s *SavedSearchService) Rename(ctx context.Context, id int64, name string) error {
	return s.store.RenameSavedSearch(ctx, id, name)
}

// UpdateFilter replaces a view's filter with the current one.
func (s *SavedSearchService) UpdateFilter(ctx context.Context, id int64, filter model.JobFilter) error {
	return s.store.UpdateSavedSearchFilter(ctx, id, expandLegacyRoles(filter))
}

// MarkViewed clears the "new" badge of a view.
func (s *SavedSearchService) MarkViewed(ctx context.Context, id int64) error {
	return s.store.MarkSavedSearchViewed(ctx, id)
}

// Delete removes a view.
func (s *SavedSearchService) Delete(ctx context.Context, id int64) error {
	return s.store.DeleteSavedSearch(ctx, id)
}
