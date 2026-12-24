package apply

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The summary on the CV ended in the middle of a word.
func TestBughuntR29CLongSummary(t *testing.T) {
	sentence := "On iki yıldır yoğun bakım hemşiresi olarak çalışıyorum. "
	for name, c := range map[string]struct{ in, suffix string }{
		"sentences":    {strings.Repeat(sentence, 20), "çalışıyorum."},
		"one sentence": {strings.Repeat("sorumluluk ", 80), "sorumluluk…"},
		"short":        {"Kaynakçı, 8 yıl", "Kaynakçı, 8 yıl"},
	} {
		p := &profile.Profile{Basics: profile.Basics{Summary: c.in}, Preferences: profile.Preferences{CareerStage: profile.StageExperienced}}
		got := BuildCV(p, Application{Lang: "tr"}).Summary
		if !strings.HasSuffix(got, c.suffix) || len([]rune(got)) > maxSummaryRunes+1 || len([]rune(got)) < min(len([]rune(c.in)), maxSummaryRunes/2) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestBughuntR29CLanguageNames(t *testing.T) {
	p := &profile.Profile{Languages: []profile.Language{{Language: "İtalyanca", Level: "B1"}, {Language: "Arabic", Level: "native"}, {Language: "Zazaca"}}}
	for lang, want := range map[string]string{"en": "Italian (B1), Arabic (Native), Zazaca", "tr": "İtalyanca (B1), Arapça (Ana dil), Zazaca"} {
		cv := BuildCV(p, Application{Lang: lang})
		if got := cv.Sections[0].Lines[0].Text; got != want {
			t.Errorf("%s: %q, want %q", lang, got, want)
		}
	}
}

func TestBughuntR29CStartDay(t *testing.T) {
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range [][3]string{
		{"2026-06-29", "tr", "29 Haziran 2026 tarihinden"}, {"2026-06-29", "en", "from 29 June 2026."},
		{"2026-06", "en", "from June 2026."}, {"2026-06-01", "tr", "Haziran 2026 tarihinden"},
	} {
		p := &profile.Profile{Preferences: profile.Preferences{EarliestStart: c[0]}}
		if got := availabilityAnswer(p, model.Job{}, c[1], now); !strings.Contains(got, c[2]) {
			t.Errorf("%s: %q lacks %q", c[0], got, c[2])
		}
	}
}

// A driver whose jobs have no bullets got a CV without any job.
func TestBughuntR29CJobsWithoutBullets(t *testing.T) {
	p := &profile.Profile{Experience: []profile.Experience{{Company: "Örnek Lojistik", Role: "Tır Şoförü", Type: "full_time", Start: "2015"}}}
	profile.Normalize(p)
	g := &Generator{LLM: &fakeRunner{answers: map[string]string{"apply_select": `{"fact_ids":[],"skills":[],"rationale_tr":""}`}}}
	sel, err := g.Select(context.Background(), p, model.Job{Title: "Şoför"})
	if err != nil {
		t.Fatal(err)
	}
	if text := CVText(BuildCV(p, Application{Lang: "tr", Selection: sel})); !strings.Contains(text, "Tır Şoförü") {
		t.Errorf("the CV lacks the job:\n%s", text)
	}
}
