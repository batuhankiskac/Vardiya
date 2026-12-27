package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestDemoData(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "Vardiya")
	const src = "../../docs/examples/profile.nurse.yaml"
	if err := run(ctx, dir, src, "tr", time.Now()); err != nil {
		t.Fatal(err)
	}
	if p, err := (profile.File{Path: filepath.Join(dir, profile.FileName)}).Load(); err != nil || p.Empty() {
		t.Fatalf("profile: %v", err)
	}
	st, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	stats, err := st.Stats(ctx)
	st.Close()
	if err != nil || stats.Jobs != len(postings) {
		t.Errorf("jobs = %d, %v", stats.Jobs, err)
	}
	if run(ctx, dir, src, "tr", time.Now()) == nil {
		t.Error("an existing data folder was written to")
	}
}
