package pipeline

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestR82ATwoPostingsOneAddress(t *testing.T) {
	text := strings.Repeat("We are looking for a nurse to join the ward and care for patients at night. ", 6)
	page := func(title, body string) string {
		return "<html><head><title>" + title + "</title></head><body><h1>" + title + "</h1><p>" + body + "</p></body></html>"
	}
	for _, c := range []struct {
		name, a, b string
		jobs       int
	}{
		{"control: path", "https://careers.example.com/job/77", "https://careers.example.com/job/78", 2},
		{"control: id", "https://careers.example.com/job?id=77", "https://careers.example.com/job?id=78", 2},
		{"control: order of parameters", "https://careers.example.com/job?id=77&l=tr", "https://careers.example.com/job?l=tr&id=77", 1},
		{"control: http and upper case host", "http://careers.example.com/job/77", "https://Careers.Example.com/job/77", 1},
		{"case of path", "https://careers.example.com/job/aBc", "https://careers.example.com/job/abC", 2},
		{"port", "https://careers.example.com:8443/job/77", "https://careers.example.com/job/77", 2},
		{"host in host", "https://eu.careers.example.com/job/77", "https://careers.example.com/job/77", 2},
		{"semicolons", "https://careers.example.com/job?id=77;lang=tr", "https://careers.example.com/job?id=78;lang=tr", 2},
		{"percent", "https://careers.example.com/job?t=100%&id=77", "https://careers.example.com/job?t=100%&id=78", 2},
		{"refid", "https://careers.example.com/job?refid=77", "https://careers.example.com/job?refid=78", 2},
		{"fragment id", "https://careers.example.com/jobs#job=77", "https://careers.example.com/jobs#job=78", 2},
		{"fragment route", "https://careers.example.com/#/job/77", "https://careers.example.com/#/job/78", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			p := New(st, llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{}))
			res, err := p.AddPage(t.Context(), c.a, page("Nurse - Berlin", text))
			if err != nil {
				t.Fatal(err)
			}
			_ = st.SetUserState(t.Context(), res.JobID, model.StateApplied)
			_, err = p.AddPage(t.Context(), c.b, page("Nurse - Hamburg", text))
			list, _ := st.ListJobs(t.Context(), model.JobFilter{}, model.Page{})
			var titles []string
			for _, j := range list.Items {
				titles = append(titles, j.Title+" ["+string(j.UserState)+"]")
			}
			if len(titles) != c.jobs {
				t.Errorf("%q, want %d (%v)", titles, c.jobs, err)
			}
		})
	}
}
