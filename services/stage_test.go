package services

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// TestDeriveStage pins the service passthrough: the UI must see exactly what
// internal/profile derives, so the stage rules stay single-sourced in Go.
func TestDeriveStage(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	nowStr := model.FormatTime(now)
	svc := new(ProfileService)
	derive := func(p profile.Profile) StageInfo {
		t.Helper()
		return svc.DeriveStage(context.Background(), p, nowStr)
	}

	t.Run("explicit stage wins", func(t *testing.T) {
		var p profile.Profile
		p.Preferences.CareerStage = profile.StageCareerChange
		got := derive(p)
		if got.Stage != profile.StageCareerChange || got.StudentMode {
			t.Errorf("stage = %q, studentMode = %v; want career_change, false", got.Stage, got.StudentMode)
		}
		if want := []string{"intern", "junior", "mid"}; !reflect.DeepEqual(got.WantedSeniority, want) {
			t.Errorf("wantedSeniority = %v, want %v", got.WantedSeniority, want)
		}
	})

	t.Run("explicit seniority list wins", func(t *testing.T) {
		var p profile.Profile
		p.Preferences.CareerStage = profile.StageStudent
		p.Preferences.SeniorityLevels = []string{"mid"}
		got := derive(p)
		if !reflect.DeepEqual(got.WantedSeniority, []string{"mid"}) {
			t.Errorf("wantedSeniority = %v, want [mid]", got.WantedSeniority)
		}
	})

	t.Run("ongoing education derives student", func(t *testing.T) {
		var p profile.Profile
		p.Education = []profile.Education{{School: "Uni", Start: "2024-09"}}
		got := derive(p)
		if got.Stage != profile.StageStudent || !got.StudentMode {
			t.Errorf("stage = %q, studentMode = %v; want student, true", got.Stage, got.StudentMode)
		}
		if want := []string{"intern", "junior"}; !reflect.DeepEqual(got.WantedSeniority, want) {
			t.Errorf("wantedSeniority = %v, want %v", got.WantedSeniority, want)
		}
	})

	t.Run("finished education and paid work derive experienced", func(t *testing.T) {
		var p profile.Profile
		p.Education = []profile.Education{{School: "Uni", Start: "2018-09", End: "2022-06"}}
		p.Experience = []profile.Experience{{Company: "Acme", Type: "full_time", Start: "2022-07"}}
		got := derive(p)
		if got.Stage != profile.StageExperienced || got.StudentMode {
			t.Errorf("stage = %q, studentMode = %v; want experienced, false", got.Stage, got.StudentMode)
		}
		if !reflect.DeepEqual(got.WantedSeniority, contract.SeniorityLevels) {
			t.Errorf("wantedSeniority = %v, want %v", got.WantedSeniority, contract.SeniorityLevels)
		}
	})

	t.Run("no evidence derives new grad", func(t *testing.T) {
		var p profile.Profile
		p.Skills = []profile.SkillGroup{{Name: "diller", Items: []profile.Skill{{Name: "Go"}}}}
		got := derive(p)
		if got.Stage != profile.StageNewGrad || !got.StudentMode {
			t.Errorf("stage = %q, studentMode = %v; want new_grad, true", got.Stage, got.StudentMode)
		}
	})

	t.Run("invalid now falls back to the current time", func(t *testing.T) {
		var p profile.Profile
		p.Preferences.CareerStage = profile.StageExperienced
		got := svc.DeriveStage(context.Background(), p, "not-a-time")
		if got.Stage != profile.StageExperienced {
			t.Errorf("stage = %q, want experienced", got.Stage)
		}
	})
}
