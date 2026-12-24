package services

import (
	"context"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// StageInfo is the derived career-stage facts of a profile, as internal/profile
// computes them. The UI reads it through ProfileService.DeriveStage so the
// stage rules (stage.go, facts.go) stay single-sourced in Go instead of being
// copied into the frontend.
type StageInfo struct {
	Stage           string   `json:"stage"`           // profile.Stage: the explicit preference or the derived stage
	StudentMode     bool     `json:"studentMode"`     // profile.StudentMode: student-only features apply
	WantedSeniority []string `json:"wantedSeniority"` // profile.WantedSeniority: the explicit list or the stage default
}

// DeriveStage computes the stage facts of p with the Go rules (profile.Stage,
// profile.StudentMode, profile.WantedSeniority). now is a model.TimeFormat
// timestamp; empty or invalid means the current time. It is a pure computation:
// nothing is loaded or saved, so the UI can call it for unsaved drafts too.
func (s *ProfileService) DeriveStage(_ context.Context, p profile.Profile, now string) StageInfo {
	t := time.Now()
	if parsed := model.ParseTime(now); !parsed.IsZero() {
		t = parsed
	}
	return StageInfo{
		Stage:           p.Stage(t),
		StudentMode:     p.StudentMode(t),
		WantedSeniority: p.WantedSeniority(t),
	}
}
