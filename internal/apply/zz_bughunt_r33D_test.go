package apply

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The export tab counted technology names as labels without a translation,
// which the package screen does not, and asked to translate "Go" and "C++".
func TestBughuntR33DVariantMissingLabels(t *testing.T) {
	ctx := context.Background()
	e, id := newEngine(t, okRunner())
	r26Typst(t, e)
	if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	p, err := e.Profile()
	if err != nil {
		t.Fatal(err)
	}
	v, err := e.LangVariant(ctx, id, "tr", false)
	if err != nil {
		t.Fatal(err)
	}
	want := untranslated(p, "tr")
	if all := len(profile.MissingLabels(p, "tr")); all == want {
		t.Fatal("the example has no technology name")
	}
	if v.Missing != want {
		t.Errorf("missing labels = %d, want %d", v.Missing, want)
	}
}
