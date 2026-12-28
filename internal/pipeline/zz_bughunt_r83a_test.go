package pipeline

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestR83ASamePage(t *testing.T) {
	text := strings.Repeat("We are looking for a nurse to join the ward and care for patients at night. ", 6)
	page := func(title string) string {
		return "<html><head><title>" + title + "</title></head><body><h1>" + title + "</h1><p>" + text + "</p></body></html>"
	}
	const h = "https://careers.example.com/"
	for _, c := range []struct {
		name, a, b string
		jobs       int
	}{
		{"control: campaign", h + "job?id=77&utm_source=mail", h + "job?id=77", 1},
		{"control: other id", h + "job?id=77", h + "job?id=78", 2},
		{"control: refid is the posting", h + "job?refid=77", h + "job?refid=78", 2},
		{"encoded letter", h + "job?id=77&city=%C4%B0zmir", h + "job?id=77&city=İzmir", 1},
		{"plus and %20", h + "job?id=77&title=Night+Nurse", h + "job?id=77&title=Night%20Nurse", 1},
		{"comma", h + "job?id=77&l=Berlin,DE", h + "job?id=77&l=Berlin%2CDE", 1},
		{"equals sign", h + "job?id=77&preview", h + "job?id=77&preview=", 1},
		{"path id, other trackingId", h + "job/77?trackingId=abc", h + "job/77?trackingId=xyz", 1},
		{"path id, other refId", h + "job/77?refId=abc", h + "job/77?refId=xyz", 1},
		{"path id, other trk", h + "job/77?trk=home", h + "job/77?trk=mail", 1},
		{"query id, other trk", h + "job?id=77&trk=home", h + "job?id=77&trk=mail", 1},
		{"refid gone", h + "job/77?refId=abc", h + "job/77", 1},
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
			_, err = p.AddPage(t.Context(), c.b, page("Nurse (urgent)"))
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
