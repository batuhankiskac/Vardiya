package pipeline

import (
	"strings"
	"testing"
)

// A dialog that is not shown (login, cookies) stands before the posting in the
// page the extension sends. Its heading must not become the title of the job.
func TestR72BHeadingOfADialogNotShown(t *testing.T) {
	text := "<p>" + strings.Repeat("You will care for patients on the night shift. ", 12) + "</p>"
	for _, c := range []struct{ name, before string }{
		{"display none", `<div role="dialog" style="display:none"><h1>Log in</h1><p>Your e-mail</p></div>`},
		{"aria-hidden", `<div role="dialog" aria-hidden="true"><h1>Log in</h1><p>Your e-mail</p></div>`},
		{"hidden parent", `<div role="dialog" hidden><h1>Log in</h1><p>Your e-mail</p></div>`},
		{"control: no dialog", ``},
		{"control: hidden heading", `<h1 hidden>Log in</h1>`},
		{"control: dialog with h2", `<div role="dialog" style="display:none"><h2>Log in</h2></div>`},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			r, err := p.AddPage(t.Context(), "https://acme.example.com/jobs/17", `<title>Night Nurse | Acme</title><body>`+c.before+`<h1>Night Nurse</h1>`+text+`</body>`)
			if err != nil {
				t.Fatal(err)
			}
			j, err := st.GetJob(t.Context(), r.JobID)
			if err != nil || j.Title != "Night Nurse" {
				t.Errorf("title %q %v, want Night Nurse", j.Title, err)
			}
		})
	}
}
