package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestCustomSourcesListedAndBrokenFilesReported(t *testing.T) {
	dir := t.TempDir()
	good := "id: demo\nname: Demo\nkind: rss\npack: tech\nrequest: {url: https://example.com/feed}\nfields: {title: title, url: link}\n"
	if err := os.WriteFile(filepath.Join(dir, "demo.yaml"), []byte(good), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.yaml"), []byte("id: ["), 0o644); err != nil {
		t.Fatal(err)
	}
	cat := sources.LoadDeclared(nil, dir)

	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SyncCompanies(context.Background(), cat.Companies()); err != nil {
		t.Fatal(err)
	}
	s := &SourceService{store: st, Declared: cat}

	list, err := s.ListSources(context.Background())
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %v", list, err)
	}
	c := list[0].Company
	if c.Slug != "x-demo" || c.Custom != sources.DeclOriginUser || c.Pack != model.PackTech || list[0].Kind != model.KindAggregator {
		t.Errorf("company: %+v kind %v", c, list[0].Kind)
	}

	info := s.CustomSources()
	if info.Dir != dir || len(info.Entries) != 2 {
		t.Fatalf("info: %+v", info)
	}
	var broken int
	for _, e := range info.Entries {
		if e.Error != "" {
			broken++
		}
	}
	if broken != 1 {
		t.Errorf("want exactly one broken entry: %+v", info.Entries)
	}
	if got := (&SourceService{}).CustomSources(); len(got.Entries) != 0 {
		t.Errorf("nil catalog: %+v", got)
	}
}
