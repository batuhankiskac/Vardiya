// Package services holds the thin Wails-bound services. They translate UI
// calls into store/collector calls and nothing more: no business logic here.
// Every exported method becomes a generated TS binding, so signatures are
// part of the frontend contract (see frontend/bindings after wails3 build).
package services

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// JobService serves the inbox.
type JobService struct {
	store *store.Store
	// Profile loads the user profile (set by main; nil in tests). ListJobs
	// uses it to fill the filter's home country when the UI leaves it empty.
	Profile func() (*profile.Profile, error)
}

// NewJobService binds the service to a store.
func NewJobService(st *store.Store) *JobService { return &JobService{store: st} }

// ListJobs returns one page of jobs matching the filter plus facet counts.
func (s *JobService) ListJobs(ctx context.Context, filter model.JobFilter, page model.Page) (model.JobList, error) {
	filter = expandLegacyRoles(filter)
	if filter.HomeCountry == "" && s.Profile != nil {
		if p, err := s.Profile(); err == nil && p != nil {
			filter.HomeCountry = p.Basics.Country
		}
	}
	return s.store.ListJobs(ctx, filter, page)
}

// GetJob returns the full job, including sanitized description and postings.
func (s *JobService) GetJob(ctx context.Context, id int64) (model.Job, error) {
	j, err := s.store.GetJob(ctx, id)
	// Again: the row may come from an imported backup, not from collect.
	j.DescriptionHTML = collect.SanitizeHTML(j.DescriptionHTML)
	if err == nil {
		if tr, terr := s.store.GetTracking(ctx, j.ID); terr == nil {
			j.UserDeadline = tr.DeadlineAt
		}
		if j.ExtractionStatus == model.ExtractionQueued {
			j.ExtractionError = s.store.RetryError(ctx, store.QueueKey(store.KindExtract, j.ID))
		}
	}
	if err == nil && j.MatchStatus == "" && s.Profile != nil {
		// Never matched: the estimate "Bugün" suggests such a job by.
		if p, perr := s.Profile(); perr == nil && !p.Empty() {
			r := model.MatchReasons{}
			r.Local, r.LocalSkills = match.LocalFit(p, j)
			j.MatchReasons = &r
		}
	}
	if j.MatchReasons != nil && j.MatchReasons.Provider != "" {
		if p, perr := s.store.Provider(ctx, j.MatchReasons.Provider); perr == nil {
			j.MatchReasons.Provider = llm.ProviderName(p)
		} else {
			j.MatchReasons.Provider = i18n.L("svc.deletedProvider")
		}
	}
	return j, err
}

// Unhide shows a hidden job again in the state it had before (an application
// stays one) and returns that state.
func (s *JobService) Unhide(ctx context.Context, id int64) (model.UserState, error) {
	return s.store.Unhide(ctx, id)
}

// SetUserState sets the triage state ("new", "saved", "hidden", ...).
func (s *JobService) SetUserState(ctx context.Context, id int64, state model.UserState) error {
	return s.store.SetUserState(ctx, id, state)
}

// SetUserField pins a field (employment_type, remote, city, country,
// seniority, language, role_category, deadline, class_years,
// graduation_window, gpa_min) to the user's value: neither extraction nor
// board refreshes overwrite it afterwards. Enumerated fields are validated.
func (s *JobService) SetUserField(ctx context.Context, id int64, field, value string) error {
	value = strings.TrimSpace(value)
	switch field {
	case "employment_type":
		switch model.EmploymentType(value) {
		case model.EmploymentInternship, model.EmploymentNewGrad, model.EmploymentFullTime, model.EmploymentPartTime, model.EmploymentContract, model.EmploymentUnknown:
		default:
			return i18n.NewError("svc.invalidEmploymentType", value)
		}
	case "remote":
		switch model.Remote(value) {
		case model.RemoteOnsite, model.RemoteHybrid, model.RemoteRemote, model.RemoteUnknown:
		default:
			return i18n.NewError("svc.invalidWorkMode", value)
		}
	case "seniority":
		if value == "unknown" {
			value = ""
		}
		if value != "" && !slices.Contains(contract.SeniorityLevels, value) {
			return i18n.NewError("svc.invalidSeniorityLevel", value)
		}
	case "role_category":
		if value != "" && !roles.Valid(value) {
			return i18n.NewError("svc.invalidRoleCategory", value)
		}
	case "city":
		value = contract.CityName(value) // as the boards' own cities
	case "country":
		value = model.CountryCode(value)
		if value != "" && len(value) != 2 {
			return i18n.NewError("svc.countryMustBeATwo")
		}
	case "language":
		if value != "" && value != model.LanguageTR && value != model.LanguageEN && value != model.LanguageOther {
			return i18n.NewError("svc.invalidLanguage", value)
		}
	case "deadline":
		if value != "" && model.ParseTime(value).IsZero() {
			return i18n.NewError("svc.invalidDate", value)
		}
	}
	if err := s.store.SetUserField(ctx, id, field, value); err != nil {
		return err
	}
	recheck(ctx, s.store, s.Profile)
	return nil
}

// recheck settles at once whether a job the user has corrected is still excluded.
// The correction itself is stored: a failure here is settled on the next look.
func recheck(ctx context.Context, st *store.Store, prof func() (*profile.Profile, error)) {
	if prof == nil {
		return
	}
	p, err := prof()
	if err == nil {
		err = match.Recheck(ctx, st, p, time.Now())
	}
	if err != nil {
		slog.Warn("recheck excluded jobs", "err", err)
	}
}
