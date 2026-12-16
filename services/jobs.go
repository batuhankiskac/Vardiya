// Package services holds the thin Wails-bound services. They translate UI
// calls into store/collector calls and nothing more: no business logic here.
// Every exported method becomes a generated TS binding, so signatures are
// part of the frontend contract (see frontend/bindings after wails3 build).
package services

import (
	"context"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// JobService serves the inbox.
type JobService struct {
	store *store.Store
}

// NewJobService binds the service to a store.
func NewJobService(st *store.Store) *JobService { return &JobService{store: st} }

// ListJobs returns one page of jobs matching the filter plus facet counts.
func (s *JobService) ListJobs(ctx context.Context, filter model.JobFilter, page model.Page) (model.JobList, error) {
	return s.store.ListJobs(ctx, filter, page)
}

// GetJob returns the full job, including sanitized description and postings.
func (s *JobService) GetJob(ctx context.Context, id int64) (model.Job, error) {
	return s.store.GetJob(ctx, id)
}

// SetUserState sets the triage state ("new", "saved", "hidden", ...).
func (s *JobService) SetUserState(ctx context.Context, id int64, state model.UserState) error {
	return s.store.SetUserState(ctx, id, state)
}

// SetUserField pins a field (employment_type, remote, city, country,
// seniority, language, role_category, deadline) to the user's value: neither
// extraction nor board refreshes overwrite it afterwards.
func (s *JobService) SetUserField(ctx context.Context, id int64, field, value string) error {
	return s.store.SetUserField(ctx, id, field, value)
}
