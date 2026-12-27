package typst

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/ulikunitz/xz"
)

// fakeTypst answers --version. On Windows a script cannot stand in for an
// .exe, so the test binary itself does (see TestMain).
func fakeTypst(t *testing.T) []byte {
	t.Helper()
	if runtime.GOOS != "windows" {
		return []byte("#!/bin/sh\necho 'typst " + Version + " (test)'\n")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		os.Stdout.WriteString("typst " + Version + " (test)\n")
		return
	}
	os.Exit(m.Run())
}

// pack builds an archive of the given kind ("tar.xz" or "zip").
func pack(t *testing.T, kind string, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	check := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	if kind == "zip" {
		zw := zip.NewWriter(&buf)
		for name, data := range files {
			w, err := zw.Create(name)
			check(err)
			_, err = w.Write(data)
			check(err)
		}
		check(zw.Close())
		return buf.Bytes()
	}
	xw, err := xz.NewWriter(&buf)
	check(err)
	tw := tar.NewWriter(xw)
	for name, data := range files {
		check(tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data)), Typeflag: tar.TypeReg}))
		_, err = tw.Write(data)
		check(err)
	}
	check(tw.Close())
	check(xw.Close())
	return buf.Bytes()
}

func installer(t *testing.T, kind string, body []byte, handler http.HandlerFunc) *Installer {
	t.Helper()
	if handler == nil {
		handler = func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v"+Version+"/a."+kind {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(body)
		}
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(body)
	return &Installer{Dir: t.TempDir(), BaseURL: srv.URL, Client: srv.Client(),
		asset: &asset{"a." + kind, hex.EncodeToString(sum[:]), int64(len(body))}}
}

// files lists every file under the data directory.
func files(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestInstall(t *testing.T) {
	for _, kind := range []string{"tar.xz", "zip"} {
		t.Run(kind, func(t *testing.T) {
			body := pack(t, kind, map[string][]byte{"typst-x/LICENSE": []byte("l"), "../../typst-x/" + exeName(): fakeTypst(t)})
			in := installer(t, kind, body, nil)
			var done, total int64
			in.Progress = func(d, n int64) { done, total = d, n }
			b, err := in.Install(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if b.Path != ManagedPath(in.Dir) || !strings.HasPrefix(b.Version, "typst "+Version) {
				t.Fatalf("binary = %+v", b)
			}
			if done != total || total != int64(len(body)) {
				t.Errorf("progress %d/%d, want %d", done, total, len(body))
			}
			if got := files(t, in.Dir); len(got) != 1 || got[0] != b.Path {
				t.Errorf("files = %v", got)
			}
			// Installed already: no second download.
			in.BaseURL = "http://127.0.0.1:1"
			if _, err := in.Install(context.Background()); err != nil {
				t.Errorf("second install: %v", err)
			}
		})
	}
}

func TestInstallConcurrent(t *testing.T) {
	body := pack(t, "zip", map[string][]byte{exeName(): fakeTypst(t)})
	in := installer(t, "zip", body, nil)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			// Linux can refuse to run a file while a sibling fork still holds its
			// writer; the loser then just fails (the service serialises calls).
			if _, err := in.Install(context.Background()); err != nil && !strings.Contains(err.Error(), "text file busy") {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := files(t, in.Dir); len(got) != 1 {
		t.Errorf("files = %v", got)
	}
}

func TestInstallFailuresLeaveNothing(t *testing.T) {
	good := func(t *testing.T) []byte { return pack(t, "tar.xz", map[string][]byte{"x/" + exeName(): fakeTypst(t)}) }
	cases := map[string]func(t *testing.T) (*Installer, context.Context){
		"wrong hash": func(t *testing.T) (*Installer, context.Context) {
			in := installer(t, "tar.xz", good(t), nil)
			in.asset.sha256 = strings.Repeat("0", 64)
			return in, context.Background()
		},
		"download longer than pinned": func(t *testing.T) (*Installer, context.Context) {
			in := installer(t, "tar.xz", good(t), nil)
			in.asset.size--
			return in, context.Background()
		},
		"executable too large": func(t *testing.T) (*Installer, context.Context) {
			in := installer(t, "tar.xz", good(t), nil)
			in.maxBinary = 4
			return in, context.Background()
		},
		"no executable": func(t *testing.T) (*Installer, context.Context) {
			return installer(t, "tar.xz", pack(t, "tar.xz", map[string][]byte{"x/README.md": []byte("r")}), nil), context.Background()
		},
		"no executable in zip": func(t *testing.T) (*Installer, context.Context) {
			return installer(t, "zip", pack(t, "zip", map[string][]byte{"x/README.md": []byte("r")}), nil), context.Background()
		},
		"does not run": func(t *testing.T) (*Installer, context.Context) {
			return installer(t, "zip", pack(t, "zip", map[string][]byte{exeName(): []byte("junk")}), nil), context.Background()
		},
		"http error": func(t *testing.T) (*Installer, context.Context) {
			return installer(t, "zip", nil, http.NotFound), context.Background()
		},
		"cancelled": func(t *testing.T) (*Installer, context.Context) {
			body := good(t)
			ctx, cancel := context.WithCancel(context.Background())
			in := installer(t, "tar.xz", body, func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write(body[:len(body)/2])
				w.(http.Flusher).Flush()
				<-r.Context().Done()
			})
			in.Progress = func(int64, int64) { cancel() }
			return in, ctx
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			in, ctx := setup(t)
			_, err := in.Install(ctx)
			if err == nil {
				t.Fatal("no error")
			}
			if name == "cancelled" && !errors.Is(err, context.Canceled) {
				t.Errorf("err = %v", err)
			}
			if got := files(t, in.Dir); len(got) != 0 {
				t.Errorf("left behind: %v", got)
			}
		})
	}
}

func TestFindManaged(t *testing.T) {
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("LOCALAPPDATA", "")
		t.Setenv("ProgramFiles", "")
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	if _, err := Find(""); err == nil {
		t.Skip("typst is installed in a system directory")
	}
	if err := os.MkdirAll(filepath.Dir(ManagedPath(dir)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ManagedPath(dir), fakeTypst(t), 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := FindIn("", dir)
	if err != nil || b.Path != ManagedPath(dir) {
		t.Fatalf("b=%+v err=%v", b, err)
	}
}

func TestAssetTable(t *testing.T) {
	for platform, a := range assets {
		if len(a.sha256) != 64 || a.size <= 0 || a.name == "" {
			t.Errorf("%s: %+v", platform, a)
		}
	}
	ci, err := os.ReadFile("../../.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{Version, assets["linux/amd64"].sha256} {
		if !bytes.Contains(ci, []byte(want)) {
			t.Errorf("ci.yml does not pin %s", want)
		}
	}
}
