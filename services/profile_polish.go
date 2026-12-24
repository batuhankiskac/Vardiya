package services

import (
	"context"

	"github.com/batuhankiskac/vardiya/internal/apply"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Profile polish: bilingual labels and the "Maddeleri güçlendir" assistant.
// Both only propose; the user confirms before anything reaches profile.yaml.

// LabelStatus tells the UI how many labels still lack a variant.
type LabelStatus struct {
	Total     int `json:"total"`
	MissingEN int `json:"missingEn"`
	MissingTR int `json:"missingTr"`
}

// LabelStatus counts the translatable labels of the stored profile.
func (s *ProfileService) LabelStatus(_ context.Context) (LabelStatus, error) {
	p, err := s.file.Load()
	if err != nil {
		return LabelStatus{}, err
	}
	return LabelStatus{Total: len(profile.Labels(p)), MissingEN: len(profile.MissingLabels(p, "en")), MissingTR: len(profile.MissingLabels(p, "tr"))}, nil
}

// TranslateLabels asks the quality model for translations of the labels
// (only labels, never facts) that have no variant for lang. Nothing is saved.
func (s *ProfileService) TranslateLabels(ctx context.Context, lang string) ([]profile.LabelProposal, error) {
	if s.runner == nil {
		return nil, i18n.NewError("svc.noLlmProviderIsConfigured")
	}
	p, err := s.file.Load()
	if err != nil {
		return nil, err
	}
	return profile.ProposeLabels(ctx, s.runner, p, lang, apply.IsBuiltinTech)
}

// ApplyLabels stores the translations the user confirmed (possibly edited).
func (s *ProfileService) ApplyLabels(ctx context.Context, lang string, edits []profile.LabelEdit) (SaveResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.file.Load()
	if err != nil {
		return SaveResult{}, err
	}
	if profile.SetLabels(cur, lang, edits) == 0 {
		return SaveResult{}, i18n.NewError("svc.noTranslationToSave")
	}
	return s.saveLocked(ctx, cur), nil
}

// WeakBullets lists the bullets the assistant can strengthen.
func (s *ProfileService) WeakBullets(_ context.Context) ([]profile.WeakBullet, error) {
	p, err := s.file.Load()
	if err != nil {
		return nil, err
	}
	return profile.WeakBullets(p), nil
}

// StrengthenQuestions returns targeted questions for the chosen bullets (the
// model tailors them; defaults are used when it is unavailable).
func (s *ProfileService) StrengthenQuestions(ctx context.Context, ids []string) ([]profile.BulletQuestions, error) {
	p, err := s.file.Load()
	if err != nil {
		return nil, err
	}
	var r profile.Runner
	if s.runner != nil {
		r = s.runner
	}
	return profile.ProposeQuestions(ctx, r, p, ids), nil
}

// StrengthenProposal is an improved bullet with validator flags.
type StrengthenProposal struct {
	profile.Strengthened
	Flags []apply.Flag `json:"flags"`
}

// StrengthenPropose turns the user's answers into improved bullets and runs
// the fabrication validator on them (sources: the old bullet and the answers).
func (s *ProfileService) StrengthenPropose(ctx context.Context, answers []profile.BulletAnswers) ([]StrengthenProposal, error) {
	if s.runner == nil {
		return nil, i18n.NewError("svc.noLlmProviderIsConfigured")
	}
	p, err := s.file.Load()
	if err != nil {
		return nil, err
	}
	props, err := profile.Strengthen(ctx, s.runner, p, answers)
	if err != nil {
		return nil, err
	}
	out := make([]StrengthenProposal, 0, len(props))
	for _, st := range props {
		out = append(out, StrengthenProposal{Strengthened: st, Flags: apply.CheckFromAnswers(p, st.BulletID, st.Text, st.Evidence)})
	}
	return out, nil
}

// StrengthenApply adds the accepted bullets (text possibly edited by the
// user) as new facts with new IDs; the answers are kept as their evidence.
func (s *ProfileService) StrengthenApply(ctx context.Context, accepted []profile.Strengthened) (SaveResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.file.Load()
	if err != nil {
		return SaveResult{}, err
	}
	ids, err := profile.AddStrengthened(cur, accepted)
	if err != nil {
		return SaveResult{}, err
	}
	if len(ids) == 0 {
		return SaveResult{}, i18n.NewError("svc.nothingToAdd")
	}
	return s.saveLocked(ctx, cur), nil
}
