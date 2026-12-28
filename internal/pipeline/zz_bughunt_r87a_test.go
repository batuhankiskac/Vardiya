package pipeline

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Two postings whose reference is longer, has a longer word before the number or a letter
// with a mark: the second must not take the place of the first.
func TestR87ARefidOtherNumbers(t *testing.T) {
	page := func(title string) string {
		text := strings.Repeat("We are looking for a "+title+" to join the team and work with us at night. ", 6)
		ld := `<script type="application/ld+json">{"@context":"https://schema.org","@type":"JobPosting","title":"` + title + `","description":"` + text + `","datePosted":"2026-12-01","hiringOrganization":{"@type":"Organization","name":"Klinikum"}}</script>`
		return "<html><head><title>" + title + "</title>" + ld + "</head><body><h1>" + title + "</h1><p>" + text + "</p></body></html>"
	}
	const u = "https://careers.example.com/index.php?option=com_jobs&Itemid=105&refid="
	for _, c := range [][2]string{
		{"KH-PFL-077", "KH-PFL-078"}, // control
		{"2026-PFLEGE-NACHT-0077", "2026-PFLEGE-NACHT-0078"},
		{"KLINIKUM-PFLEGE-2026-077", "KLINIKUM-PFLEGE-2026-078"},
		{"PFLEGE077", "PFLEGE078"},
		{"JOB0077", "JOB0078"}, // control
		{"JOBS0077", "JOBS0078"},
		{"K%C3%96LN-077", "K%C3%96LN-078"},
		{"%23077", "%23078"},
		{"077%2C2026", "078%2C2026"},
	} {
		st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		p := New(st, llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{}))
		res, err := p.AddPage(t.Context(), u+c[0], page("Nurse"))
		if err != nil {
			t.Fatal(err)
		}
		_ = st.SetUserState(t.Context(), res.JobID, model.StateApplied)
		_, err = p.AddPage(t.Context(), u+c[1], page("Cook"))
		l, _ := st.ListJobs(t.Context(), model.JobFilter{}, model.Page{})
		var got []string
		for _, j := range l.Items {
			got = append(got, j.Title+" ["+string(j.UserState)+"]")
		}
		if len(got) != 2 {
			t.Errorf("%v: %q (%v), want two jobs", c, got, err)
		}
	}
}
