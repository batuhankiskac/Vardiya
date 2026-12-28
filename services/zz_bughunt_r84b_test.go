package services

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/apply"
	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Round 84, reviewer B. profile.ids is not in a backup: on a new computer the ID of an
// employer deleted before the backup goes to the next one, and an old package prints the
// work done at the first under the second (R81B-1 again).
func TestR84BPackageAfterARestore(t *testing.T) {
	const old = "Cared for patients on the ward every night."
	for _, c := range []struct {
		name    string
		restore bool
		fresh   bool // into an empty data folder
		company string
	}{
		{"control: no restore", false, false, "Özel İzmir Klinik"},
		{"control: restored on the same computer", true, false, "Özel İzmir Klinik"},
		{"control: new computer, another first word", true, true, "Deniz Klinik"},
		{"new computer, the same first word", true, true, "Özel İzmir Klinik"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			s, st, f, dir := newVariantProfileService(t)
			p := *profile.New()
			p.Basics.Name = "Ayşe Örnek"
			p.Experience = []profile.Experience{{Company: "Merkez Eczane", Role: "Assistant", Start: "2019-01", End: "2020-01", Bullets: []profile.Bullet{{Text: "Sorted deliveries."}}},
				{Company: "Özel Ankara Hastanesi", Role: "Nurse", Start: "2021-01", Bullets: []profile.Bullet{{Text: old}}}}
			res := s.Save(ctx, p)
			if !res.OK {
				t.Fatalf("%+v", res)
			}
			j := model.Job{CanonicalKey: "k", Source: model.ATSLever, SourceID: "1", URL: "https://example.org/1", Title: "Nurse", Company: "Acme", CompanySlug: "acme", DescriptionText: "Nurse for patients on the ward at night.",
				Postings: []model.Posting{{Source: model.ATSLever, SourceID: "1", URL: "https://example.org/1"}}}
			if _, err := st.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{j}); err != nil {
				t.Fatal(err)
			}
			if _, err := (&apply.Engine{Store: st, Profile: f.Load, DataDir: dir}).GenerateLocal(ctx, 1, "en", ""); err != nil {
				t.Fatal(err)
			}
			next := *res.Doc.Profile
			next.Experience = slices.Clone(next.Experience[:1])
			if r := s.Save(ctx, next); !r.OK {
				t.Fatalf("%+v", r)
			}
			if c.restore {
				zip := filepath.Join(t.TempDir(), "b.zip")
				if _, err := backup.Export(ctx, st.DB(), dir, "t", zip); err != nil {
					t.Fatal(err)
				}
				st.Close()
				if c.fresh {
					dir = t.TempDir()
				}
				if _, err := backup.StageImport(zip, dir); err != nil {
					t.Fatal(err)
				}
				if _, err := backup.ApplyPending(dir); err != nil {
					t.Fatal(err)
				}
				es, _ := os.ReadDir(dir)
				for _, e := range es {
					t.Log(e.Name())
				}
				var err error
				name := "t.db"
				if _, e := os.Stat(filepath.Join(dir, "vardiya.db")); e == nil {
					name = "vardiya.db"
				}
				if st, err = store.Open(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
				defer st.Close()
				f = profile.File{Path: filepath.Join(dir, profile.FileName)}
				s = NewProfileService(f, st, nil)
			}
			doc, err := s.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			now := *doc.Profile
			now.Experience = append(slices.Clone(now.Experience), profile.Experience{Company: c.company, Role: "Receptionist", Start: "2023-01", Bullets: []profile.Bullet{{Text: "Answered the phone."}}})
			if r := s.Save(ctx, now); !r.OK {
				t.Fatalf("%+v", r)
			}
			cur, err := f.Load()
			if err != nil {
				t.Fatal(err)
			}
			v, err := (&apply.Engine{Store: st, Profile: f.Load, DataDir: dir}).Get(ctx, 1)
			if err != nil || v == nil {
				t.Fatal(v, err)
			}
			for _, sec := range apply.BuildCV(cur, v.Application).Sections {
				for _, en := range sec.Entries {
					if slices.Contains(en.Bullets, old) {
						t.Errorf("CV: %q at %q has %q", en.Title, en.Subtitle, old)
					}
				}
			}
		})
	}
}
