package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/docs"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// ProfileService serves the Profile screen: the master profile (YAML file in
// the data dir), its validation, and the CV text import.
type ProfileService struct {
	file   profile.File
	store  *store.Store
	runner profile.Runner

	mu sync.Mutex // serialises read-modify-write of the file
}

// NewProfileService binds the service to the profile file.
func NewProfileService(file profile.File, st *store.Store, r profile.Runner) *ProfileService {
	return &ProfileService{file: file, store: st, runner: r}
}

// ServiceStartup records the current profile version so match results can be
// recognised as stale (or fresh) from the first list request.
func (s *ProfileService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if s.file.Exists() {
		if p, err := s.file.Load(); err == nil {
			_ = s.store.SetSetting(ctx, store.SettingProfileVersion, profile.MatchVersion(p))
		}
	}
	return nil
}

// ProfileDoc is the profile as the editor shows it.
type ProfileDoc struct {
	Profile *profile.Profile `json:"profile"`
	YAML    string           `json:"yaml"`
	Issues  []profile.Issue  `json:"issues"`
	Exists  bool             `json:"exists"`  // a profile file is on disk
	Version string           `json:"version"` // profile.MatchVersion
	// LoadError is set when profile.yaml exists but cannot be parsed. Profile
	// is then nil and YAML holds the raw file text, so the raw-YAML tab can
	// show the error and let the user repair the file (saving the empty form
	// would otherwise overwrite it).
	LoadError string `json:"loadError"`
}

func doc(p *profile.Profile, exists bool) ProfileDoc {
	text, _ := profile.Marshal(p)
	return ProfileDoc{Profile: p, YAML: text, Issues: nonNilIssues(profile.Validate(p)), Exists: exists, Version: profile.MatchVersion(p)}
}

func nonNilIssues(i []profile.Issue) []profile.Issue {
	if i == nil {
		return []profile.Issue{}
	}
	return i
}

// Get returns the stored profile (empty when none exists yet).
func (s *ProfileService) Get(ctx context.Context) (ProfileDoc, error) {
	p, err := s.file.Load()
	if err != nil {
		raw, rerr := os.ReadFile(s.file.ActivePath())
		if rerr != nil {
			return ProfileDoc{}, err // not a parse problem: report the original error
		}
		return ProfileDoc{YAML: string(raw), Issues: []profile.Issue{}, Exists: true, LoadError: err.Error()}, nil
	}
	return doc(p, s.file.Exists()), nil
}

// Variants lists the default profile plus every named variant.
func (s *ProfileService) Variants(_ context.Context) ([]profile.VariantInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.file.ListVariants()
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []profile.VariantInfo{}
	}
	return list, nil
}

// CreateVariant copies the active profile to a new variant and makes it active.
func (s *ProfileService) CreateVariant(ctx context.Context, slug string) (ProfileDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.file.CreateVariant(slug); err != nil {
		return ProfileDoc{}, err
	}
	if err := s.file.SetActive(slug); err != nil {
		return ProfileDoc{}, err
	}
	p, err := s.file.Load()
	if err != nil {
		return ProfileDoc{}, err
	}
	if s.store != nil {
		_ = s.store.SetSetting(ctx, store.SettingProfileVersion, profile.MatchVersion(p))
	}
	return doc(p, s.file.Exists()), nil
}

// SetActiveVariant switches the active variant and records its profile version
// so match results and packages are judged against the chosen variant.
func (s *ProfileService) SetActiveVariant(ctx context.Context, slug string) (ProfileDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.file.ActiveName()
	if err := s.file.SetActive(slug); err != nil {
		return ProfileDoc{}, err
	}
	p, err := s.file.Load()
	if err != nil {
		_ = s.file.SetActive(prev) // keep the previous variant active when the new one cannot load
		return ProfileDoc{}, err
	}
	if s.store != nil {
		_ = s.store.SetSetting(ctx, store.SettingProfileVersion, profile.MatchVersion(p))
	}
	return doc(p, s.file.Exists()), nil
}

// DeleteVariant removes a named variant; the default and active variants are refused.
func (s *ProfileService) DeleteVariant(_ context.Context, slug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.file.DeleteVariant(slug)
}

// SaveResult is the outcome of a save: OK is false when validation errors
// kept the file untouched.
type SaveResult struct {
	OK     bool            `json:"ok"`
	Error  string          `json:"error"` // YAML syntax or similar, when no profile could be built
	Issues []profile.Issue `json:"issues"`
	Doc    ProfileDoc      `json:"doc"`
}

func (s *ProfileService) save(ctx context.Context, p *profile.Profile) SaveResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	issues, err := s.file.Save(p)
	d := doc(p, s.file.Exists())
	if err != nil {
		return SaveResult{OK: false, Error: err.Error(), Issues: nonNilIssues(issues), Doc: d}
	}
	// Match results computed against another version are now stale.
	_ = s.store.SetSetting(ctx, store.SettingProfileVersion, d.Version)
	return SaveResult{OK: true, Issues: nonNilIssues(issues), Doc: d}
}

// Save validates and stores a profile edited in the form.
func (s *ProfileService) Save(ctx context.Context, p profile.Profile) SaveResult {
	return s.save(ctx, &p)
}

// YAMLCheck is the live validation of the raw YAML tab.
type YAMLCheck struct {
	OK      bool             `json:"ok"`
	Error   string           `json:"error"` // syntax / unknown key
	Issues  []profile.Issue  `json:"issues"`
	Profile *profile.Profile `json:"profile"` // normalized, when parsing worked
}

// CheckYAML parses and validates YAML text without saving it.
func (s *ProfileService) CheckYAML(_ context.Context, text string) YAMLCheck {
	p, err := profile.Parse(text)
	if err != nil {
		return YAMLCheck{Error: err.Error(), Issues: []profile.Issue{}}
	}
	issues := nonNilIssues(profile.Validate(p))
	return YAMLCheck{OK: !profile.HasErrors(issues), Issues: issues, Profile: p}
}

// SaveYAML stores the profile given as YAML text.
func (s *ProfileService) SaveYAML(ctx context.Context, text string) SaveResult {
	p, err := profile.Parse(text)
	if err != nil {
		return SaveResult{Error: err.Error(), Issues: []profile.Issue{}, Doc: ProfileDoc{Issues: []profile.Issue{}}}
	}
	return s.save(ctx, p)
}

// Render returns the YAML text of a profile edited in the form (for the raw
// YAML tab); the profile is normalized but not saved.
func (s *ProfileService) Render(_ context.Context, p profile.Profile) (string, error) {
	profile.Normalize(&p)
	return profile.Marshal(&p)
}

// Example returns the fictional example profile (not saved) so the user can
// look at the format or try matching.
func (s *ProfileService) Example(_ context.Context) (ProfileDoc, error) {
	p, err := profile.Parse(docs.ExampleProfile)
	if err != nil {
		return ProfileDoc{}, err
	}
	return doc(p, false), nil
}

// ExampleNames lists the fictional example profiles ("student", "accountant",
// "nurse" ...) the UI can offer next to Example.
func (s *ProfileService) ExampleNames(_ context.Context) []string {
	return docs.ExampleNames()
}

// ExampleNamed returns one fictional example profile by name (not saved);
// "" or "student" is the same as Example.
func (s *ProfileService) ExampleNamed(_ context.Context, name string) (ProfileDoc, error) {
	text, ok := docs.Example(name)
	if !ok {
		return ProfileDoc{}, fmt.Errorf("örnek profil bulunamadı: %q", name)
	}
	p, err := profile.Parse(text)
	if err != nil {
		return ProfileDoc{}, err
	}
	return doc(p, false), nil
}

// ImportCV asks the quality-routed model for facts in pasted CV text and
// returns the reviewable changes (nothing is saved).
func (s *ProfileService) ImportCV(ctx context.Context, cvText string) (profile.ImportProposal, error) {
	if s.runner == nil {
		return profile.ImportProposal{}, errors.New("LLM sağlayıcısı yapılandırılmamış")
	}
	cur, err := s.file.Load()
	if err != nil {
		return profile.ImportProposal{}, err
	}
	return profile.ProposeFromCV(ctx, s.runner, cur, cvText)
}

// ApplyImport applies the changes the user accepted and saves the profile.
func (s *ProfileService) ApplyImport(ctx context.Context, accepted []profile.ImportChange) (SaveResult, error) {
	s.mu.Lock()
	cur, err := s.file.Load()
	s.mu.Unlock()
	if err != nil {
		return SaveResult{}, err
	}
	next, err := profile.ApplyImport(cur, accepted)
	if err != nil {
		return SaveResult{}, err
	}
	return s.save(ctx, next), nil
}
