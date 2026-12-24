package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// An invitation from one company must not move the job of another one that its
// text only mentions.
func TestBughuntR27DMentionedCompany(t *testing.T) {
	targets := []model.ResponseTarget{
		{JobID: 1, Company: "Leeds City Council", Title: "Clerk", State: "applied"},
		{JobID: 2, Company: "Initech", Title: "Welder", State: "applied"},
	}
	for text, want := range map[string]int64{
		"We would like to invite you to an interview at Leeds on Monday.":                         0,
		"We were impressed by your time at Initech and would like to invite you to an interview.": 0,
		"We would like to invite you to an interview for the Welder position at Initech.":         2,
	} {
		m := emailimport.Message{From: "hr@globex.com", FromName: "Globex HR", Subject: "Interview", Text: text}
		r, ok := emailimport.ClassifyResponse(m)
		if !ok || r.Kind != emailimport.ResponseInterview {
			t.Fatalf("no interview: %s", text)
		}
		if got, _, _ := emailimport.MatchResponseTarget(r, m, targets); got.JobID != want {
			t.Errorf("job %d, want %d: %s", got.JobID, want, text)
		}
	}
}
