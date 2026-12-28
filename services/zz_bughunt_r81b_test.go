package services

import (
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/apply"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 81, reviewer B. The ID of a job is made of the first word of the employer ("exp.ozel").
// The one of a deleted job is given to the next employer that starts with the same word, and
// a package made before prints the old work under the new employer (PF-2 is the same for the
// last sentence of one job).
func TestR81BPackageAfterAnEntryIsReplaced(t *testing.T) {
	const old = "Cared for patients on the ward every night."
	bl := func(ts ...string) (out []profile.Bullet) {
		for _, s := range ts {
			out = append(out, profile.Bullet{Text: s})
		}
		return
	}
	for _, c := range []struct {
		name string
		edit func(p *profile.Profile)
		save int // number of saves: 2 = the deletion is saved on its own
	}{
		{"control: deleted, nothing new", func(p *profile.Profile) { p.Experience = p.Experience[:1] }, 1},
		{"control: a new employer with another first word", func(p *profile.Profile) {
			p.Experience = append(p.Experience[:1], profile.Experience{Company: "Deniz Klinik", Role: "Receptionist", Bullets: bl("Answered the phone.")})
		}, 1},
		{"control: a new employer next to the old one", func(p *profile.Profile) {
			p.Experience = append(p.Experience, profile.Experience{Company: "Özel İzmir Klinik", Role: "Receptionist", Bullets: bl("Answered the phone.")})
		}, 1},
		{"a new employer with the same first word", func(p *profile.Profile) {
			p.Experience = append(p.Experience[:1], profile.Experience{Company: "Özel İzmir Klinik", Role: "Receptionist", Bullets: bl("Answered the phone.")})
		}, 1},
		{"the same, the deletion saved first", func(p *profile.Profile) {
			p.Experience = append(p.Experience[:1], profile.Experience{Company: "Özel İzmir Klinik", Role: "Receptionist", Bullets: bl("Answered the phone.")})
		}, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			s, st, f, dir := newVariantProfileService(t)
			p := *profile.New()
			p.Basics.Name = "Ayşe Örnek"
			p.Experience = []profile.Experience{{Company: "Merkez Eczane", Role: "Assistant", Start: "2019-01", End: "2020-01", Bullets: bl("Sorted deliveries.")},
				{Company: "Özel Ankara Hastanesi", Role: "Nurse", Start: "2021-01", Bullets: bl(old)}}
			res := s.Save(ctx, p)
			if !res.OK {
				t.Fatalf("%+v", res)
			}
			j := model.Job{CanonicalKey: "k", Source: model.ATSLever, SourceID: "1", URL: "https://example.org/1", Title: "Nurse", Company: "Acme", CompanySlug: "acme", DescriptionText: "Nurse for patients on the ward at night.",
				Postings: []model.Posting{{Source: model.ATSLever, SourceID: "1", URL: "https://example.org/1"}}}
			if _, err := st.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{j}); err != nil {
				t.Fatal(err)
			}
			e := &apply.Engine{Store: st, Profile: f.Load, DataDir: dir}
			v, err := e.GenerateLocal(ctx, 1, "en", "")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(v.BulletViews, func(b apply.BulletView) bool { return b.Text == old }) {
				t.Fatalf("the package lacks the sentence: %+v", v.BulletViews)
			}
			next := *res.Doc.Profile
			if c.save == 2 {
				only := next
				only.Experience = slices.Clone(next.Experience[:1])
				if r := s.Save(ctx, only); !r.OK {
					t.Fatalf("%+v", r)
				}
			}
			next.Experience = slices.Clone(next.Experience)
			c.edit(&next)
			if r := s.Save(ctx, next); !r.OK {
				t.Fatalf("%+v", r)
			}
			now, err := f.Load()
			if err != nil {
				t.Fatal(err)
			}
			v, err = e.Get(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			for _, sec := range apply.BuildCV(now, v.Application).Sections {
				for _, en := range sec.Entries {
					there := slices.ContainsFunc(now.Experience, func(x profile.Experience) bool {
						return x.Company == en.Subtitle && slices.ContainsFunc(x.Bullets, func(b profile.Bullet) bool { return b.Text == old })
					})
					if slices.Contains(en.Bullets, old) && !there {
						var flags []apply.Flag
						for _, b := range v.BulletViews {
							if b.Text == old {
								flags = b.Flags
							}
						}
						t.Errorf("CV: %q at %q has %q (flags %+v, stale %v)", en.Title, en.Subtitle, old, flags, v.Stale)
					}
				}
			}
		})
	}
}
