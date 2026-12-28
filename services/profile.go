package services

import (
	"context"
	"encoding/base64"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/docs"
	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/doctext"
	"github.com/batuhankiskac/vardiya/internal/fsx"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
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
			_ = s.store.SetSetting(ctx, model.SettingProfileVersion, profile.MatchVersion(p))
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

// doc is the profile with the text as it is in the file, comments included.
func (s *ProfileService) doc(p *profile.Profile) ProfileDoc {
	d := doc(p, s.file.Exists())
	if text, err := s.file.Text(p, ""); err == nil {
		d.YAML = text
	}
	return d
}

func nonNilIssues(i []profile.Issue) []profile.Issue {
	if i == nil {
		return []profile.Issue{}
	}
	return i
}

// Get returns the stored profile (empty when none exists yet). The file may have
// been edited outside the app: scores of the profile before that are stale then.
func (s *ProfileService) Get(ctx context.Context) (ProfileDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.file.Load()
	if err != nil {
		raw, rerr := fsx.ReadFile(s.file.ActivePath())
		if rerr != nil {
			return ProfileDoc{}, err // not a parse problem: report the original error
		}
		return ProfileDoc{YAML: string(raw), Issues: []profile.Issue{}, Exists: true, LoadError: err.Error()}, nil
	}
	d := s.doc(p)
	if d.Exists && s.store != nil {
		_ = s.store.SetSetting(ctx, model.SettingProfileVersion, d.Version)
	}
	return d, nil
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
	prev := s.file.ActiveName()
	if err := s.file.CreateVariant(slug); err != nil {
		return ProfileDoc{}, err
	}
	// Once the variant file exists, any later failure must take it back off
	// disk: the UI reported an error and a retry with the same slug must not
	// hit "bu adda bir varyant zaten var".
	cleanup := func(cause error) error {
		errs := []error{cause}
		if s.file.ActiveName() == slug {
			// The pointer already moved: put the previous variant back first,
			// otherwise DeleteVariant refuses to remove the active one.
			if err := s.file.SetActive(prev); err != nil {
				errs = append(errs, err)
			}
		}
		if err := s.file.DeleteVariant(slug); err != nil {
			errs = append(errs, err)
		}
		return errors.Join(errs...)
	}
	if err := s.file.SetActive(slug); err != nil {
		return ProfileDoc{}, cleanup(err)
	}
	p, err := s.file.Load()
	if err != nil {
		return ProfileDoc{}, cleanup(err)
	}
	if s.store != nil {
		_ = s.store.SetSetting(ctx, model.SettingProfileVersion, profile.MatchVersion(p))
	}
	return s.doc(p), nil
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
		_ = s.store.SetSetting(ctx, model.SettingProfileVersion, profile.MatchVersion(p))
	}
	return s.doc(p), nil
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
	return s.saveLocked(ctx, p)
}

func (s *ProfileService) saveLocked(ctx context.Context, p *profile.Profile) SaveResult {
	return s.saveWith(ctx, p, s.file.Save)
}

func (s *ProfileService) saveWith(ctx context.Context, p *profile.Profile, save func(*profile.Profile) ([]profile.Issue, error)) SaveResult {
	if prev, err := s.file.Load(); err == nil {
		profile.DropStaleLabels(prev, p)
	}
	issues, err := save(p)
	d := s.doc(p)
	if err != nil {
		return SaveResult{OK: false, Error: err.Error(), Issues: nonNilIssues(issues), Doc: d}
	}
	// Match results computed against another version are now stale.
	_ = s.store.SetSetting(ctx, model.SettingProfileVersion, d.Version)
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
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveWith(ctx, p, func(p *profile.Profile) ([]profile.Issue, error) { return s.file.SaveText(p, text) })
}

// Render returns the YAML text of a profile edited in the form (for the raw
// YAML tab); the profile is normalized but not saved. The comments
// are those of written, the text typed there before, or of the file.
func (s *ProfileService) Render(_ context.Context, p profile.Profile, written string) (string, error) {
	profile.Normalize(&p)
	return s.file.Text(&p, written)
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
		return ProfileDoc{}, i18n.NewError("svc.sampleProfileNotFound", name)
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
		return profile.ImportProposal{}, i18n.NewError("svc.noLlmProviderIsConfigured")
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
	defer s.mu.Unlock()
	cur, err := s.file.Load()
	if err != nil {
		return SaveResult{}, err
	}
	next, err := profile.ApplyImport(cur, profile.StillFits(cur, accepted))
	if err != nil {
		return SaveResult{}, err
	}
	return s.saveLocked(ctx, next), nil
}

// CVFile is the text read out of a dropped or picked CV file.
type CVFile struct {
	Text   string `json:"text"`
	Method string `json:"method"` // pdftotext | go-pdf | docx | text
	// Warning explains a likely bad extraction (e.g. a scanned PDF with no
	// text layer); the UI then offers the paste fallback.
	Warning string `json:"warning"`
}

// CVTextFromFile extracts plain text from a CV file (PDF, DOCX or TXT) sent
// by the UI as base64 (drag and drop or <input type=file>). Nothing is
// stored and no model is called; the UI passes the text on to ImportCV.
func (s *ProfileService) CVTextFromFile(ctx context.Context, name, dataBase64 string) (CVFile, error) {
	if i := strings.Index(dataBase64, ","); i >= 0 && strings.HasPrefix(dataBase64, "data:") {
		dataBase64 = dataBase64[i+1:] // tolerate a data: URL from FileReader
	}
	data, err := base64.StdEncoding.DecodeString(dataBase64)
	if err != nil {
		return CVFile{}, i18n.NewError("svc.couldNotReadTheFile")
	}
	text, method, err := doctext.Extract(ctx, name, data)
	if err != nil {
		return CVFile{}, err
	}
	out := CVFile{Text: text, Method: method}
	if n := len([]rune(strings.TrimSpace(text))); n < 80 {
		out.Warning = i18n.L("svc.fileNoText")
	}
	return out, nil
}

// PrefSuggestion is what the onboarding can prefill in "Ne arıyorsun?" from
// the saved profile (usually right after a CV import). Fields are empty when
// the profile says nothing; the user still reviews and saves them.
type PrefSuggestion struct {
	CareerStage string   `json:"careerStage"` // derived stage (profile.Stage), "" without a profile
	TargetRoles []string `json:"targetRoles"` // most recent experience roles, newest first
	Cities      []string `json:"cities"`      // basics.city
	Country     string   `json:"country"`     // country of basics.city, "" when unknown
}

// SuggestPrefs derives onboarding preference defaults from the active
// profile: nothing is invented, every value is a profile fact.
func (s *ProfileService) SuggestPrefs(_ context.Context) (PrefSuggestion, error) {
	p, err := s.file.Load()
	if err != nil {
		return PrefSuggestion{TargetRoles: []string{}, Cities: []string{}}, err
	}
	return suggestPrefs(p, time.Now()), nil
}

// maxSuggestedRoles bounds the target roles proposed from experience.
const maxSuggestedRoles = 3

func suggestPrefs(p *profile.Profile, now time.Time) PrefSuggestion {
	out := PrefSuggestion{TargetRoles: []string{}, Cities: []string{}}
	if p == nil || p.Empty() {
		return out
	}
	// Explicit stage stays; otherwise derive it from education/experience.
	out.CareerStage = p.Stage(now)
	// Newest first: ongoing entries (no end), then by end, then by start.
	ex := append([]profile.Experience(nil), p.Experience...)
	sort.SliceStable(ex, func(i, j int) bool {
		ei, ej := ex[i].End, ex[j].End
		if (ei == "") != (ej == "") {
			return ei == ""
		}
		if ei != ej {
			return ei > ej
		}
		return ex[i].Start > ex[j].Start
	})
	seen := map[string]bool{}
	for _, e := range ex {
		r := strings.TrimSpace(e.Role)
		k := textnorm.Key(r) // Turkish-aware fold: "ELEMANI" == "elemanı"
		if r == "" || seen[k] {
			continue
		}
		seen[k] = true
		out.TargetRoles = append(out.TargetRoles, r)
		if len(out.TargetRoles) == maxSuggestedRoles {
			break
		}
	}
	if c := strings.TrimSpace(p.Basics.City); c != "" {
		out.Cities = append(out.Cities, c)
		_, out.Country = contract.ResolvePlace(c, "", "")
	}
	return out
}
