package services

import (
	"context"

	"github.com/batuhankiskac/vardiya/internal/apply"
)

// SetTemplate selects the CV template ("classic" or "modern") of a package.
func (s *ApplyService) SetTemplate(ctx context.Context, jobID int64, template string) (*apply.View, error) {
	return s.eng.SetTemplate(ctx, jobID, template)
}

// PlainTextCV returns the CV as plain text for copy-paste forms.
func (s *ApplyService) PlainTextCV(ctx context.Context, jobID int64) (string, error) {
	return s.eng.PlainText(ctx, jobID)
}

// LinkedIn suggests a headline and About text grounded on the CV's facts;
// fresh asks for a new one.
func (s *ApplyService) LinkedIn(ctx context.Context, jobID int64, fresh bool) (apply.LinkedInResult, error) {
	return s.eng.LinkedIn(ctx, jobID, fresh)
}

// CVInLanguage renders the CV in another language ("tr" or "en"), writes the
// PDF into the application folder and returns its text and validator
// flags; fresh asks for a new wording.
func (s *ApplyService) CVInLanguage(ctx context.Context, jobID int64, lang string, fresh bool) (apply.LangVariant, error) {
	return s.eng.LangVariant(ctx, jobID, lang, fresh)
}
