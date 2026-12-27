// file: internal/store/zz_bughunt_r53c_test.go
package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// An update of the shipped list brings a board the user had added by hand.
func TestR53ShippedListAddsABoardTheUserHas(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	boards := func() (n int) {
		list, err := st.Companies(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range list {
			if c.ATS == model.ATSLever && c.Board == "acme" {
				n++
			}
		}
		return n
	}
	if err := st.SyncCompanies(ctx, []model.Company{{Slug: "other", Name: "Other", ATS: model.ATSLever, Board: "other"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddUserCompany(ctx, model.Company{Slug: "u-acme", Name: "Acme", ATS: model.ATSLever, Board: "acme"}); err != nil {
		t.Fatal(err)
	}
	if n := boards(); n != 1 {
		t.Fatalf("control: %d", n)
	}
	if err := st.SyncCompanies(ctx, []model.Company{
		{Slug: "other", Name: "Other", ATS: model.ATSLever, Board: "other"},
		{Slug: "acme", Name: "Acme", ATS: model.ATSLever, Board: "acme"}}); err != nil {
		t.Fatal(err)
	}
	if n := boards(); n != 1 {
		t.Errorf("the board is fetched %d times per run, want 1", n)
	}
}
