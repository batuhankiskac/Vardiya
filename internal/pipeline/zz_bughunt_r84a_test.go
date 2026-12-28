package pipeline

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Two postings that only "refid" tells apart, at an address with a number that names no
// posting: a menu item (Joomla), a page (TYPO3), a year, a language, a version.
func TestR84ARefidBesideAnotherNumber(t *testing.T) {
	page := func(title string) string {
		text := strings.Repeat("We are looking for a "+title+" to join the team and work with us at night. ", 6)
		ld := `<script type="application/ld+json">{"@context":"https://schema.org","@type":"JobPosting","title":"` + title + `","description":"` + text + `","datePosted":"2026-12-01","hiringOrganization":{"@type":"Organization","name":"Klinikum"}}</script>`
		return "<html><head><title>" + title + "</title>" + ld + "</head><body><h1>" + title + "</h1><p>" + text + "</p></body></html>"
	}
	const h = "https://careers.example.com/"
	for _, c := range []struct {
		name, a, b string
		jobs       int
	}{
		{"control: no other number", h + "job?refid=77", h + "job?refid=78", 2},
		{"control: posting in the path, visit in refId", h + "job/77?refId=abc", h + "job/77?refId=xyz", 1},
		{"control: id beside a page number", h + "index.php?id=12&job=77", h + "index.php?id=12&job=78", 2},
		{"menu item", h + "index.php?option=com_jobs&Itemid=105&refid=77", h + "index.php?option=com_jobs&Itemid=105&refid=78", 2},
		{"page id", h + "index.php?id=12&refid=77", h + "index.php?id=12&refid=78", 2},
		{"year in the path", h + "karriere-2026/stelle?refid=77", h + "karriere-2026/stelle?refid=78", 2},
		{"version in the path", h + "v2/job?refid=77", h + "v2/job?refid=78", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			p := New(st, llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{}))
			res, err := p.AddPage(t.Context(), c.a, page("Nurse"))
			if err != nil {
				t.Fatal(err)
			}
			_ = st.SetUserState(t.Context(), res.JobID, model.StateApplied)
			second := "Cook"
			if c.jobs == 1 {
				second = "Nurse"
			}
			two, err := p.AddPage(t.Context(), c.b, page(second))
			list, _ := st.ListJobs(t.Context(), model.JobFilter{}, model.Page{})
			var titles []string
			for _, j := range list.Items {
				titles = append(titles, j.Title+" ["+string(j.UserState)+"]")
			}
			if len(titles) != c.jobs {
				t.Errorf("%q, want %d jobs (created %v, %v)", titles, c.jobs, two.Created, err)
			}
		})
	}
}

// The same with pages that do not describe the posting as data.
func TestR84ARefidPlainPages(t *testing.T) {
	const h = "https://careers.example.com/"
	for _, u := range []string{h + "job?refid=", h + "index.php?option=com_jobs&Itemid=105&refid="} {
		for _, second := range []string{"Nurse (nights)", "Cook"} {
			t.Run(u+second, func(t *testing.T) {
				page := func(title string) string {
					text := strings.Repeat("We are looking for a "+title+" to join the team and care for patients. ", 6)
					return "<html><head><title>" + title + "</title></head><body><h1>" + title + "</h1><p>" + text + "</p></body></html>"
				}
				st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
				if err != nil {
					t.Fatal(err)
				}
				defer st.Close()
				p := New(st, llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{}))
				res, err := p.AddPage(t.Context(), u+"77", page("Nurse"))
				if err != nil {
					t.Fatal(err)
				}
				_ = st.SetUserState(t.Context(), res.JobID, model.StateApplied)
				two, err := p.AddPage(t.Context(), u+"78", page(second))
				list, _ := st.ListJobs(t.Context(), model.JobFilter{}, model.Page{})
				var got []string
				for _, j := range list.Items {
					full, _ := st.GetJob(t.Context(), j.ID)
					got = append(got, j.Title+" ["+string(j.UserState)+"] "+full.URL)
				}
				if len(got) != 2 || !strings.HasSuffix(strings.Join(got, "|"), "7") && !strings.Contains(strings.Join(got, "|"), "refid=78") {
					t.Errorf("%q (created %v, %v)", got, two.Created, err)
				}
			})
		}
	}
}
