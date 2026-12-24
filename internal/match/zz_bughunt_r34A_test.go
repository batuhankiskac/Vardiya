package match

import (
	"fmt"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 33 joins the places of an opening listed once per town. For a chain with
// hundreds of towns the prompt became mostly places, and as the prompt decides
// whether a result is current, each town added or closed cost a new scoring.
func TestBughuntR34AManyPlacesInPrompt(t *testing.T) {
	towns := make([]string, 400)
	for i := range towns {
		towns[i] = fmt.Sprintf("Town%d, TN", i)
	}
	job := func(n int) string {
		return jobPromptText(model.Job{Title: "Cashier", Company: "Acme", LocationText: strings.Join(towns[:n], " / ")})
	}
	if len(job(400)) > 2000 {
		t.Errorf("prompt has %d bytes", len(job(400)))
	}
	if job(400) != job(399) {
		t.Error("one more town changes the prompt")
	}
	if p := job(5); !strings.Contains(p, "Location: Town0, TN / Town1, TN / Town2, TN / Town3, TN / Town4, TN\n") {
		t.Errorf("few places must stay: %s", p)
	}
}
