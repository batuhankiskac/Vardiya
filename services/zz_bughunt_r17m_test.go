package services

import (
	"context"
	"sync"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// A translation proposed for one profile must not be written onto the entry
// that has the same position in another.
func TestBughuntR17MLabelsOfAnotherProfile(t *testing.T) {
	p := profile.New()
	p.Education = []profile.Education{{School: "B Okulu"}}
	if n := profile.SetLabels(p, "en", []profile.LabelEdit{{Key: "education[0].school", Base: "A Okulu", Text: "A School"}}); n != 0 || p.Education[0].SchoolEN != "" {
		t.Errorf("label of another school written: %q", p.Education[0].SchoolEN)
	}
	if n := profile.SetLabels(p, "en", []profile.LabelEdit{{Key: "education[0].school", Base: "B Okulu", Text: "B School"}}); n != 1 {
		t.Error("own label not written")
	}
}

// Two edits at the same time: both must be in the file.
func TestBughuntR17MApplyWhileApplying(t *testing.T) {
	s, ctx := r17mProfile(t)
	for range 200 {
		p := profile.New()
		p.Education = []profile.Education{{ID: "edu.a", School: "A Okulu", Field: "Alan"}}
		if r := s.Save(ctx, *p); !r.OK {
			t.Fatal(r.Error, r.Issues)
		}
		var wg sync.WaitGroup
		for _, e := range []profile.LabelEdit{{Key: "education[0].school", Base: "A Okulu", Text: "A School"}, {Key: "education[0].field", Base: "Alan", Text: "Field"}} {
			wg.Go(func() {
				if r, err := s.ApplyLabels(ctx, "en", []profile.LabelEdit{e}); err != nil || !r.OK {
					t.Error(err, r.Error)
				}
			})
		}
		wg.Wait()
		d, err := s.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if e := d.Profile.Education[0]; e.SchoolEN == "" || e.FieldEN == "" {
			t.Fatalf("an edit was lost: %q %q", e.SchoolEN, e.FieldEN)
		}
	}
}

func r17mProfile(t *testing.T) (*ProfileService, context.Context) {
	s, _, _, _ := newVariantProfileService(t)
	return s, context.Background()
}
