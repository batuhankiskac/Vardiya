package pipeline

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Round 81, reviewer B. The address of a posting the user added before is looked up letter by
// letter (postingAddress, showsAnother), though pageKey knows that "?utm_source=mail", "www."
// and a slash at the end name the same page. With another such address the page counts as
// never seen: an edited title makes a second job, and a login wall becomes a job.
func TestR81BSameManualPageUnderAnotherAddress(t *testing.T) {
	const first = "https://careers.example.com/job/77?utm_source=mail"
	text := strings.Repeat("We are looking for a nurse to join the ward and care for patients at night. ", 6)
	wall := "Please sign in with your account to continue. " + strings.Repeat("Forgot your password? Create a new account here. ", 4)
	page := func(title, body string) string {
		return "<html><head><title>" + title + "</title></head><body><h1>" + title + "</h1><p>" + body + "</p></body></html>"
	}
	for _, c := range []struct {
		name, url, title, body string
		jobs                   int // in the pool afterwards
	}{
		{"control: the same address again", first, "Nurse", text, 1},
		{"control: the same address, title edited", first, "Nurse (urgent)", text, 1},
		{"control: the same address, login wall", first, "Sign in", wall, 1},
		{"control: other address, same title", "https://careers.example.com/job/77", "Nurse", text, 1},
		{"control: another posting of the site", "https://careers.example.com/job/78", "Nurse (urgent)", text, 2},
		{"without the campaign, title edited", "https://careers.example.com/job/77", "Nurse (urgent)", text, 1},
		{"other campaign, title edited", "https://careers.example.com/job/77?utm_source=linkedin", "Nurse (urgent)", text, 1},
		{"with www, title edited", "https://www.careers.example.com/job/77", "Nurse (urgent)", text, 1},
		{"slash at the end, title edited", "https://careers.example.com/job/77/", "Nurse (urgent)", text, 1},
		{"without the campaign, login wall", "https://careers.example.com/job/77", "Sign in", wall, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			p := New(st, llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{}))
			res, err := p.AddPage(t.Context(), first, page("Nurse", text))
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetUserState(t.Context(), res.JobID, model.StateApplied); err != nil {
				t.Fatal(err)
			}
			again, err := p.AddPage(t.Context(), c.url, page(c.title, c.body))
			list, lerr := st.ListJobs(t.Context(), model.JobFilter{}, model.Page{})
			if lerr != nil {
				t.Fatal(lerr)
			}
			var titles []string
			for _, j := range list.Items {
				titles = append(titles, j.Title+" ["+string(j.UserState)+"]")
			}
			if len(list.Items) != c.jobs {
				t.Errorf("%d jobs in the pool, want %d: %q (answer: %+v, %v)", len(list.Items), c.jobs, titles, again, err)
			}
		})
	}
}
