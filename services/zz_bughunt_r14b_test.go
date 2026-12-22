package services

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

type r14Doer func(*http.Request) (*http.Response, error)

func (f r14Doer) Do(r *http.Request) (*http.Response, error) { return f(r) }

func r14Store(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func r14Programs(t *testing.T) *ProgramsService {
	page, err := os.ReadFile("../internal/programs/testdata/youthall_open.html")
	if err != nil {
		t.Fatal(err)
	}
	return NewProgramsService(r14Store(t), nil, webfetch.New(r14Doer(func(r *http.Request) (*http.Response, error) {
		body, code := string(page), 200
		if r.URL.Path == "/robots.txt" {
			body, code = "", 404
		}
		return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})))
}

// The same page copied from a shared link is the same program.
func TestBughuntR14BProgramSharedLink(t *testing.T) {
	s := r14Programs(t)
	ctx := context.Background()
	const u = "https://www.youthall.com/tr/yetenek-programlari/ornek-program"
	a, err := s.AddFromURL(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{u + "/", u + "#basvuru", u + "?utm_source=linkedin"} {
		b, err := s.AddFromURL(ctx, v)
		if err != nil {
			t.Fatal(err)
		}
		if a != b {
			t.Errorf("%s added a second copy (%d, %d)", v, a, b)
		}
	}
}

func TestBughuntR14BStaleProgram(t *testing.T) {
	s := r14Programs(t)
	ctx := context.Background()
	id, err := s.Add(ctx, ProgramInput{Company: "İğdır Örnek", Name: "Işık Stajı", Type: "summer_internship"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Track(ctx, id, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	t.Log(s.SetWindow(ctx, id, 2027, "2027-01-01", ""), s.Track(ctx, id, 3))
	if l, err := s.List(ctx); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
	var n int
	s.store.DB().QueryRow(`SELECT COUNT(*) FROM program_tracking`).Scan(&n)
	if n != 0 {
		t.Error("tracking row left behind")
	}
}

func TestBughuntR14BVariantsConcurrent(t *testing.T) {
	dir := t.TempDir()
	f := profile.File{Path: filepath.Join(dir, profile.FileName)}
	s := NewProfileService(f, r14Store(t), nil)
	ctx := context.Background()
	p := profile.New()
	p.Basics.Name = "Deniz Örnek"
	if r := s.Save(ctx, *p); !r.OK {
		t.Fatal(r)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(4)
		go func() { defer wg.Done(); s.CreateVariant(ctx, "en") }()
		go func() { defer wg.Done(); s.SetActiveVariant(ctx, "main") }()
		go func() { defer wg.Done(); q := *profile.New(); q.Basics.Name = "Deniz Örnek"; s.Save(ctx, q) }()
		go func() { defer wg.Done(); s.DeleteVariant(ctx, "en") }()
	}
	wg.Wait()
	d, err := s.Get(ctx)
	if err != nil || d.LoadError != "" || d.Profile.Basics.Name != "Deniz Örnek" {
		t.Fatalf("%+v %v", d, err)
	}
	v, err := s.Variants(ctx)
	act := 0
	for _, x := range v {
		if x.Error != "" {
			t.Errorf("%+v", x)
		}
		if x.Active {
			act++
		}
	}
	if err != nil || act != 1 {
		t.Errorf("%+v %v", v, err)
	}
}
