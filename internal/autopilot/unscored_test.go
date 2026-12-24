package autopilot

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestUnscoredEligible(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	mk := func(title string, et model.EmploymentType) model.Job {
		j := mkJob(title, "Acme", "İstanbul", et, "software", "Go backend stajı için açıklama metni yeterince uzun.")
		j.URL = "https://example.com/" + title
		return j
	}
	ids, _, err := st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{
		mk("Intern A", model.EmploymentInternship), // eligible
		mk("Intern B", model.EmploymentInternship), // already ranked: not unscored
		mk("Senior", model.EmploymentFullTime),     // fails the employment filter
		mk("Intern C", model.EmploymentInternship), // hidden by the user: not "new"
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveMatch(ctx, ids[1], store.MatchRecord{Status: model.MatchRanked, Score: 80, At: model.FormatTime(now)}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, ids[3], model.StateHidden); err != nil {
		t.Fatal(err)
	}
	prof := &profile.Profile{Skills: []profile.SkillGroup{{Name: "lang", Items: []profile.Skill{{Name: "Go"}}}}}
	prof.Preferences.EmploymentTypes = []string{"internship"}

	total, eligible, err := match.UnscoredEligible(ctx, st, prof, now)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(eligible) != 1 || eligible[0] != ids[0] {
		t.Errorf("total=%d eligible=%v, want 2 and [%d]", total, eligible, ids[0])
	}
	// No profile: the pool is counted but nothing is offered for scoring.
	total, eligible, err = match.UnscoredEligible(ctx, st, nil, now)
	if err != nil || total != 2 || len(eligible) != 0 {
		t.Errorf("nil profile: total=%d eligible=%v err=%v", total, eligible, err)
	}
	today, err := BuildToday(ctx, st, prof, Status{Threshold: 60}, now)
	if err != nil {
		t.Fatal(err)
	}
	if today.Unscored != 2 || today.UnscoredEligible != 1 || !today.HasProfile {
		t.Errorf("today = %d/%d profile=%v", today.Unscored, today.UnscoredEligible, today.HasProfile)
	}
	// No education/experience: derived stage new_grad → student mode on.
	if !today.StudentMode {
		t.Error("new-grad profile: studentMode = false")
	}
	prof.Preferences.CareerStage = profile.StageExperienced
	if today, _ = BuildToday(ctx, st, prof, Status{Threshold: 60}, now); today.StudentMode {
		t.Error("experienced profile: studentMode = true")
	}
	if today, _ = BuildToday(ctx, st, nil, Status{Threshold: 60}, now); today.StudentMode {
		t.Error("no profile: studentMode = true")
	}
}
