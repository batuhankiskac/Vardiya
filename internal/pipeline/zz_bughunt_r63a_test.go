package pipeline

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The page sent first was a login wall with a title noPosting does not know. The user
// hides that job and sends the posting: "job in use" also means hidden, so it is refused
// for good, also when it was stored before and is only sent again.
func TestR63AAPostingBesideAHiddenWall(t *testing.T) {
	const link = "https://www.linkedin.com/jobs/view/4012345678/"
	page := func(h1, text string) string {
		return `<head><title>` + h1 + `</title></head><main><h1>` + h1 + `</h1><p>` + strings.Repeat(text, 6) + `</p></main>`
	}
	for _, c := range []struct {
		name          string
		state         model.UserState
		before, wants bool // the posting was sent once before the state changed; it is to be accepted
	}{
		{"control: untouched", model.StateNew, false, true},
		{"control: saved", model.StateSaved, false, false},
		{"hidden", model.StateHidden, false, true},
		{"hidden after the posting was stored", model.StateHidden, true, true},
		{"saved after the posting was stored", model.StateSaved, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			a, err := p.AddPage(t.Context(), link, page("Welcome back", r60aWall))
			if err != nil {
				t.Fatal(err)
			}
			var first AddResult
			if c.before {
				if first, err = p.AddPage(t.Context(), link, page("Servis Hemşiresi", r60aNurse)); err != nil || first.JobID == a.JobID {
					t.Fatal("setup:", first, err)
				}
			}
			if c.state != model.StateNew {
				if err := st.SetUserState(t.Context(), a.JobID, c.state); err != nil {
					t.Fatal(err)
				}
			}
			b, err := p.AddPage(t.Context(), link, page("Servis Hemşiresi", r60aNurse))
			if (err == nil) != c.wants {
				t.Fatalf("accepted = %v, want %v: %v", err == nil, c.wants, err)
			}
			if c.before && err == nil && b.JobID != first.JobID {
				t.Errorf("stored a second time: %d and %d", first.JobID, b.JobID)
			}
		})
	}
}
