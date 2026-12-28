package autopilot

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 63, reviewer B: the weekly digest in the English UI.
func TestR63BEnglishDigest(t *testing.T) {
	old := i18n.Current()
	defer i18n.SetCurrent(old)
	page := func(lang string, n int) string {
		i18n.SetCurrent(lang)
		return Digest{From: "2026-04-27T10:00:00Z", To: "2026-05-04T10:00:00Z", NewJobs: n,
			Summary: model.WeeklySummary{Applied: n, Responses: n}}.HTML()
	}
	one := page("en", 1)
	for _, bad := range []string{"<b>1</b>new jobs", "<b>1</b>applications", "<b>1</b>responses"} {
		if strings.Contains(one, bad) {
			t.Errorf("English page says %q", bad)
		}
	}
	if strings.Contains(one, "04.05.2026") {
		t.Error("English page writes 4 May as 04.05.2026; the English UI writes 4 May 2026")
	}
	if two := page("en", 2); !strings.Contains(two, "<b>2</b>new jobs") {
		t.Error("control: two new jobs")
	}
	if tr := page("tr", 1); !strings.Contains(tr, "<b>1</b>yeni ilan") || !strings.Contains(tr, "04.05.2026") {
		t.Error("control: the Turkish page")
	}
}
