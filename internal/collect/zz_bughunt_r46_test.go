package collect

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestR46CoOp(t *testing.T) {
	for _, c := range []struct {
		title string
		want  model.EmploymentType
	}{
		{"Accounting, Co-op", model.EmploymentInternship},               // control
		{"Mechanical Engineering Co-op", model.EmploymentInternship},    // control
		{"Customer Team Member - Co-op Food", model.EmploymentFullTime}, // control
		{"Customer Success Co-op", model.EmploymentInternship},
		{"Customer Service Co-op, Fall 2025", model.EmploymentInternship},
		{"Customer Insights Analyst Co-op", model.EmploymentInternship},
		{"Device Driver Co-op", model.EmploymentInternship},
		{"Security Guard - Co-op", model.EmploymentFullTime},
		{"Warehouse Operative, Co-op", model.EmploymentFullTime},
	} {
		if got := ClassifyEmployment(c.title, model.EmploymentFullTime); got != c.want {
			t.Errorf("%q: %s, want %s", c.title, got, c.want)
		}
	}
	for _, s := range []string{"Yarı ve Tam Zamanlı Garson", "Tam ve Yarı Zamanlı Garson"} { // the first: control
		if got := ClassifyEmployment(s, model.EmploymentUnknown); got != model.EmploymentUnknown {
			t.Errorf("%q: %s", s, got)
		}
	}
}
