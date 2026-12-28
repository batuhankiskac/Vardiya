package services

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/batuhankiskac/vardiya/data"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// settingPackAuto is "1" on installs created with pack-aware seeding (a fresh
// database at first start) and "0" on databases that already existed; only
// "1" lets role categories switch pack sources on and off.
const settingPackAuto = "sources.pack_auto"

// settingPackManualPrefix + slug is "1" once the user toggled that source by
// hand; automatic pack handling never touches it again.
const settingPackManualPrefix = "sources.pack_manual."

func (s *SourceService) loadProfile() *profile.Profile {
	if s.Profile == nil {
		return nil
	}
	p, err := s.Profile()
	if err != nil {
		return nil
	}
	return p
}

// adjustCompany fills the queries of a general platform from the profile when
// the user has not configured any. User-configured queries are never touched.
func (s *SourceService) adjustCompany(_ context.Context, co model.Company) model.Company {
	return s.withProfileQueries(co)
}

// fetchedCompany notes what a source was searched for, once it has answered.
func (s *SourceService) fetchedCompany(co model.Company) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asked == nil {
		s.asked = map[string][]string{}
	}
	s.asked[co.Slug] = co.Queries
}

// profileChangedQueries reports whether a source would now be searched for
// something else than in its last fetch, which ran before the profile was saved.
func (s *SourceService) profileChangedQueries(co model.Company) bool {
	now := s.withProfileQueries(co)
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(co.Queries) == 0 && len(now.Queries) > 0 && !slices.Equal(now.Queries, s.asked[co.Slug])
}

func (s *SourceService) withProfileQueries(co model.Company) model.Company {
	if len(co.Queries) > 0 {
		return co
	}
	p := s.loadProfile()
	if p == nil {
		return co
	}
	roles, cities := p.Preferences.TargetRoles, p.Preferences.Cities
	switch co.ATS {
	case model.ATSKariyer:
		co.Queries = sources.QueriesFromProfile(roles, cities)
	case model.ATSISKUR:
		// The İŞKUR search text is a title phrase; a city is not part of it.
		co.Queries = sources.QueriesFromProfile(roles, nil)
	case model.ATSSecretCV:
		co.Queries = sources.SecretCVPathsFromCities(cities)
	}
	return co
}

// isTechProfile reports whether any role category is in the Teknoloji group.
func isTechProfile(categories []string) bool {
	for _, c := range categories {
		if slices.Contains(roles.Technical, c) {
			return true
		}
	}
	return false
}

// packBySlug maps curated slugs to their pack ("tech", "public"); empty for most.
func packBySlug() map[string]string {
	out := map[string]string{}
	list, err := data.Companies()
	if err != nil {
		return out
	}
	for _, c := range list {
		if c.Pack != "" {
			out[c.Slug] = c.Pack
		}
	}
	return out
}

// englishNotes maps the Turkish notes of the curated sources to the English ones.
func englishNotes() map[string]string {
	out := map[string]string{}
	list, err := data.Companies()
	if err != nil {
		return out
	}
	for _, c := range list {
		out[c.Note] = c.NoteEN
	}
	return out
}

// packs is packBySlug plus the packs of declarative sources.
func (s *SourceService) packs() map[string]string {
	out := packBySlug()
	for _, c := range s.Declared.Companies() {
		if c.Pack != "" {
			out[c.Slug] = c.Pack
		}
	}
	return out
}

// initPackSeeding records, once, whether this install follows pack-aware
// seeding: only a database without any jobs does. Existing users keep every
// source they already use.
func (s *SourceService) initPackSeeding(ctx context.Context) {
	if _, err := s.store.GetSetting(ctx, settingPackAuto); err == nil {
		return
	} else if !errors.Is(err, store.ErrNoSetting) {
		return
	}
	v := "0"
	if st, err := s.store.Stats(ctx); err == nil && st.Jobs == 0 {
		v = "1"
	}
	_ = s.store.SetSetting(ctx, settingPackAuto, v)
}

// ApplyPackDefaults switches pack sources on for tech profiles and off for
// the rest on installs with pack-aware seeding (see settingPackAuto). Sources
// the user toggled by hand are left alone. Cheap and idempotent: called at
// startup and before every full fetch so a profile change takes effect.
func (s *SourceService) ApplyPackDefaults(ctx context.Context) error {
	if v, err := s.store.GetSetting(ctx, settingPackAuto); err != nil || v != "1" {
		return nil
	}
	p := s.loadProfile()
	if p == nil {
		return nil
	}
	if len(p.Preferences.RoleCategories) > 0 && p.Preferences.WantedRoles() == nil {
		return nil // a category written by hand that the app does not know says nothing
	}
	want := isTechProfile(p.Preferences.RoleCategories)
	packs := s.packs()
	list, err := s.store.SourceStatuses(ctx)
	if err != nil {
		return err
	}
	for _, st := range list {
		// Only the Teknoloji paketi follows role categories; other packs
		// (kamu) are grouping only and serve every profession.
		if packs[st.Company.Slug] != model.PackTech {
			continue
		}
		if m, _ := s.store.GetSetting(ctx, settingPackManualPrefix+st.Company.Slug); m == "1" {
			continue
		}
		if st.Company.Disabled == !want {
			continue
		}
		if err := s.store.SetCompanyDisabled(ctx, st.Company.Slug, !want); err != nil {
			return err
		}
	}
	return nil
}

// studentMode reports whether student/early-career features apply. Without a
// readable profile it is true so nothing is hidden by accident.
func studentMode(p *profile.Profile) bool {
	return p == nil || p.StudentMode(time.Now())
}
