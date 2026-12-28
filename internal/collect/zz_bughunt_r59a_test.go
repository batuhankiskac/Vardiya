package collect

import (
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// A board whose page states the type of employment (JSON-LD): the level that an
// older version misread in the title stays, also when the posting is fetched again.
func TestR59ALevelOfATitleWithAKnownType(t *testing.T) {
	ctx := t.Context()
	for _, c := range []struct {
		name, title, level, want string
		src                      map[string]string
	}{
		{"control: nothing known", "Sistem Yöneticisi", "manager", "", nil},
		{"control: a manager", "Satış Müdürü", "manager", "manager", map[string]string{"employment_type": "jsonld"}},
		{"control: the AI read the level", "Sistem Yöneticisi", "senior", "senior", map[string]string{"seniority": "llm"}},
		{"the type is known", "Sistem Yöneticisi", "manager", "", map[string]string{"employment_type": "jsonld"}},
		{"the user corrected the type", "Sistem Yöneticisi", "manager", "", map[string]string{"employment_type": "user"}},
	} {
		st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		job := func(level string) model.Job {
			src := map[string]string{}
			for k, v := range c.src {
				src[k] = v
			}
			return model.Job{CanonicalKey: "k", Source: model.ATSManual, SourceID: "1", URL: "https://x/1", Title: c.title, Company: "Acme", CompanySlug: "acme",
				EmploymentType: model.EmploymentFullTime, Seniority: level, FieldSrc: src,
				Postings: []model.Posting{{Source: model.ATSManual, SourceID: "1", URL: "https://x/1"}}}
		}
		ids, _, err := st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{job(c.level)}) // as the older version stored it
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetSetting(ctx, SettingTitlesAgain, "pending"); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadTitlesAgainOnce(ctx, st); err != nil {
			t.Fatal(err)
		}
		fresh := job(ClassifySeniority(c.title, model.EmploymentFullTime))
		delete(fresh.FieldSrc, "seniority")
		if _, _, err := st.UpsertJobs(ctx, "2026-12-02T00:00:00Z", []model.Job{fresh}); err != nil {
			t.Fatal(err)
		}
		if j, err := st.GetJob(ctx, ids[0]); err != nil || j.Seniority != c.want {
			t.Errorf("%s: %q has the level %q, want %q (%v)", c.name, c.title, j.Seniority, c.want, err)
		}
	}
}
