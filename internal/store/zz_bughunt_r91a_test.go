package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Letters that are the name are no legal form: M&S and M&Co are two retailers.
func TestR91ALettersOfANameAreNoLegalForm(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"Acme A.Ş.", "Acme", true}, {"Acme GmbH", "ACME", true}, {"Acme Ltd. Şti.", "Acme", true}, {"Acme & Co", "Acme", true}, {"Acme S.A.", "Acme", true}, // controls
		{"Acme Foods", "Acme", false}, {"AG Insurance", "Insurance", false},
		{"M&S", "M&Co", false}, {"C&A", "C&S", false}, {"Plan A", "Plan", false},
	} {
		if got := EmployerSlug(c.a) == EmployerSlug(c.b); got != c.same {
			t.Errorf("%s (%s) and %s (%s): one employer is %v", c.a, EmployerSlug(c.a), c.b, EmployerSlug(c.b), got)
		}
	}
}

// The migration writes the notes on two such employers into one: nothing takes that apart.
func TestR91AMigrationKeepsNotesApart(t *testing.T) {
	ctx := context.Background()
	st := openTest(t)
	old := map[string]string{"M&S": "ms", "M&Co": "mco", "Acme A.Ş.": "acmeas", "Acme": "acme"}
	i := 0
	for name, key := range old {
		i++
		if _, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{r11dJob(model.ATSKariyer, "kariyer", string(rune('0'+i)), key+"|nurse|", name)}); err != nil {
			t.Fatal(err)
		}
		if _, err := st.db.Exec(`UPDATE jobs SET company = ? WHERE title = ?`, name, name); err != nil {
			t.Fatal(err)
		}
		if err := st.SetCompanyNotes(ctx, key, "about "+name); err != nil {
			t.Fatal(err)
		}
	}
	b, err := migrationFS.ReadFile("migrations/1360_legal_forms.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(string(b)); err != nil {
		t.Fatal(err)
	}
	if n, _ := st.CompanyNotes(ctx, EmployerSlug("Acme")); len(n) != len("about Acme\n\nabout Acme A.Ş.") { // control
		t.Errorf("notes of Acme: %q", n)
	}
	for _, name := range []string{"M&S", "M&Co"} {
		if n, _ := st.CompanyNotes(ctx, EmployerSlug(name)); n != "about "+name {
			t.Errorf("notes of %s: %q", name, n)
		}
	}
}
