package pipeline

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestR86ASamePage(t *testing.T) {
	const j = "https://careers.example.com/index.php?option=com_jobs&Itemid=105&refid="
	for _, c := range []struct {
		name, a, b string
		same       bool
	}{
		{"control: letters are a visit", "https://a.com/job/77?refId=abc%2Bq%3D%3D", "https://a.com/job/77?refId=xyz", true},
		{"control: uuid", "https://a.com/job/77?refId=6f1c2a34-9d1b-4c11-8a55-0123456789ab", "https://a.com/job/77?refId=7f1c2a34-9d1b-4c11-8a55-0123456789ab", true},
		{"control: linkedin token", "https://a.com/job/77?refId=0Yc%2BZ1a8QvWnqkT9w2x3yA%3D%3D", "https://a.com/job/77?refId=9Bc%2BZ1a8QvWnqkT9w2x3yB%3D%3D", true},
		{"control: JOB-2026-0077", j + "JOB-2026-0077", j + "JOB-2026-0078", false},
		{"four letters", j + "PFLE-077", j + "PFLE-078", false},
		{"two groups of letters", j + "KH-PFL-077", j + "KH-PFL-078", false},
		{"year first", j + "2026-PFL-077", j + "2026-PFL-078", false},
		{"brackets", j + "77%20(2026)", j + "78%20(2026)", false},
		{"letters end", j + "77-EN", j + "78-EN", false},
	} {
		if got := samePage(c.a, c.b); got != c.same {
			t.Errorf("%s: %v, want %v", c.name, got, c.same)
		}
	}
}

func TestR86ARefidWithLetters(t *testing.T) {
	page := func(title string) string {
		text := strings.Repeat("We are looking for a "+title+" to join the team and work with us at night. ", 6)
		ld := `<script type="application/ld+json">{"@context":"https://schema.org","@type":"JobPosting","title":"` + title + `","description":"` + text + `","datePosted":"2026-12-01","hiringOrganization":{"@type":"Organization","name":"Klinikum"}}</script>`
		return "<html><head><title>" + title + "</title>" + ld + "</head><body><h1>" + title + "</h1><p>" + text + "</p></body></html>"
	}
	const u = "https://careers.example.com/index.php?option=com_jobs&Itemid=105&refid="
	for _, c := range [][2]string{{"JOB-2026-0077", "JOB-2026-0078"}, {"PFLE-077", "PFLE-078"}, {"KH-PFL-077", "KH-PFL-078"}, {"2026-PFL-077", "2026-PFL-078"}} {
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
