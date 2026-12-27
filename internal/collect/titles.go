package collect

import (
	"context"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// SettingTitlesAgain is armed ('pending') by migration 1244.
const SettingTitlesAgain = "cleanup.titles.1244"

// ReadTitlesAgainOnce corrects the level and type of the stored jobs whose title
// was misread, once. What the user, the board's data or the extraction said is
// kept, and so is a type the title does not name. Returns the number of jobs.
func ReadTitlesAgainOnce(ctx context.Context, st *store.Store) (int, error) {
	if v, err := st.GetSetting(ctx, SettingTitlesAgain); err != nil || v != "pending" {
		return 0, nil
	}
	n, err := st.CorrectTitles(ctx, func(title, level string, et model.EmploymentType) (string, model.EmploymentType) {
		t := textnorm.Fold(title)
		named := et == model.EmploymentInternship && reInternship.MatchString(t) || et == model.EmploymentNewGrad && reNewGrad.MatchString(t) ||
			et == model.EmploymentPartTime && rePartTime.MatchString(t)
		// "Full time" as the board's word: only a title that insists wins over it.
		if named && ClassifyEmployment(title, model.EmploymentFullTime) != et {
			et = ClassifyEmployment(title, model.EmploymentUnknown)
			if level == "intern" {
				level = ""
			}
		}
		if level == "" || level == "intern" {
			return level, et
		}
		return ClassifySeniority(title, et), et
	})
	if err != nil {
		return n, err
	}
	return n, st.SetSetting(ctx, SettingTitlesAgain, "done")
}
