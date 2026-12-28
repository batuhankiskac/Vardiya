package pipeline

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestR85ASamePage(t *testing.T) {
	const j = "https://careers.example.com/index.php?option=com_jobs&Itemid=105&refid="
	for _, c := range []struct {
		name, a, b string
		same       bool
	}{
		{"control: numbers", j + "77", j + "78", false},
		{"control: long numbers", j + "123456789012345678901234567890", j + "123456789012345678901234567891", false},
		{"control: one empty", j + "", j + "78", true},
		{"control: letters are a visit", "https://a.com/job/77?refId=abc%2Bq%3D%3D", "https://a.com/job/77?refId=xyz", true},
		{"control: uuid", "https://a.com/job/77?refId=6f1c2a34-9d1b-4c11-8a55-0123456789ab", "https://a.com/job/77?refId=7f1c2a34-9d1b-4c11-8a55-0123456789ab", true},
		{"number with a dash", j + "2026-0077", j + "2026-0078", false},
		{"letters before the number", j + "R77", j + "R78", false},
		{"slash", j + "77%2F2026", j + "78%2F2026", false},
	} {
		if got := samePage(c.a, c.b); got != c.same {
			t.Errorf("%s: %v, want %v", c.name, got, c.same)
		}
	}
}

// The number of a posting is often written with its year.
func TestR85ARefidWithYear(t *testing.T) {
	page := func(title string) string {
		text := strings.Repeat("We are looking for a "+title+" to join the team and work with us at night. ", 6)
		ld := `<script type="application/ld+json">{"@context":"https://schema.org","@type":"JobPosting","title":"` + title + `","description":"` + text + `","datePosted":"2026-12-01","hiringOrganization":{"@type":"Organization","name":"Klinikum"}}</script>`
		return "<html><head><title>" + title + "</title>" + ld + "</head><body><h1>" + title + "</h1><p>" + text + "</p></body></html>"
	}
	const u = "https://careers.example.com/index.php?option=com_jobs&Itemid=105&refid="
	for _, c := range [][2]string{{"77", "78"}, {"2026-0077", "2026-0078"}, {"R77", "R78"}} {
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
