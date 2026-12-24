package webfetch

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/salary"
)

func TestBughuntR33CHourlyDecimals(t *testing.T) {
	jps := ParseJobPostings(`<script type="application/ld+json">{"@type":"JobPosting","title":"Nurse",
		"baseSalary":{"currency":"USD","value":{"minValue":28.125,"maxValue":31.25,"unitText":"HOUR"}}}</script>`)
	if len(jps) != 1 {
		t.Fatal(jps)
	}
	if r, ok := salary.Parse(jps[0].SalaryText); !ok || r.Min != 28.13 || r.Max != 31.25 {
		t.Errorf("%q = %+v %v", jps[0].SalaryText, r, ok)
	}
}
