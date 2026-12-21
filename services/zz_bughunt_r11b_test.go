package services

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR11BEnglishTexts(t *testing.T) {
	ctx := context.Background()
	defer i18n.SetCurrent(i18n.Current())
	i18n.SetCurrent(i18n.EN)
	es, st, _ := newEmailService(t)
	if _, err := (&MatchService{store: st}).StartFiltered(ctx, model.JobFilter{}, false); err == nil || strings.Contains(err.Error(), "listede") {
		t.Errorf("matching an empty list: %v", err)
	}
	if _, err := es.AddCandidates(ctx, make([]emailimport.Candidate, 1000)); err == nil || strings.Contains(err.Error(), "tek seferde") {
		t.Errorf("too many candidates: %v", err)
	}
}
