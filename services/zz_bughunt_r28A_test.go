package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// An agency or a parent company writes from its own domain about a job at
// another company: that job is the one that moves, in the usual wordings.
func TestBughuntR28AJobAtSisterCompany(t *testing.T) {
	targets := []model.ResponseTarget{
		{JobID: 1, Company: "Leeds City Council", Title: "Clerk", State: "applied"},
		{JobID: 2, Company: "Initech", Title: "Welder", State: "applied"},
	}
	for _, c := range []struct {
		subject, text string
		want          int64
	}{
		{"Interview at Initech", "Dear Dan,\n\nWe would like to invite you to an interview on Monday.", 2},
		{"Welder at Initech", "Dear Dan,\n\nWe would like to invite you to an interview on Monday.", 2},
		{"Interview", "We would like to invite you to an interview at Initech. We look forward to it.", 2},
		{"Interview", "You have been selected for an interview with the team at Initech on Monday.", 2},
		{"Interview", "Thank you for your interest in working at Initech. We would like to invite you to an interview.", 2},
		{"Interview", "Thanks for taking the time to apply for the Welder job at Initech. We would like to invite you to an interview.", 2},
		{"Interview", "Regarding your application for the full time role at Initech, we would like to invite you to an interview.", 2},
		{"Mülakat", "Merhaba,\n\nInitech firmasında görüşmek için sizi pazartesi günü davet ediyoruz.", 2},
		{"Interview", "We would like to invite you to an interview at Leeds on Monday.", 0},
		{"Interview", "We were impressed by your time at Initech and would like to invite you to an interview.", 0},
		{"Interview", "Your five years at Initech impressed us. We would like to invite you to an interview.", 0},
		{"Interview", "You are currently working at Initech, so we would like to invite you to an interview in the evening.", 0},
		{"Mülakat", "Merhaba,\n\nInitech firmasındaki deneyiminiz bizi etkiledi. Sizi mülakata davet ediyoruz.", 0},
		{"Mülakat", "Merhaba,\n\nInitech firmasında çalıştığınızı gördük. Sizi mülakata davet ediyoruz.", 0},
	} {
		m := emailimport.Message{From: "hr@globex.com", FromName: "Globex HR", Subject: c.subject, Text: c.text}
		r, ok := emailimport.ClassifyResponse(m)
		if !ok || r.Kind != emailimport.ResponseInterview {
			t.Errorf("no interview (%v): %s", r.Kind, c.text)
			continue
		}
		if got, _, _ := emailimport.MatchResponseTarget(r, m, targets); got.JobID != c.want {
			t.Errorf("job %d, want %d: %s | %s", got.JobID, c.want, c.subject, c.text)
		}
	}
}
