package typst

import (
	"archive/tar"
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ulikunitz/xz"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// Version is the typst release Install downloads. To change it, change the
// asset table below (and the copy of it in .github/workflows/ci.yml): the
// checksums are what makes the download trustworthy.
const Version = "0.15.1"

const releaseURL = "https://github.com/typst/typst/releases/download"

// asset is one official release archive. size is its exact length and the
// limit of the download.
type asset struct {
	name   string
	sha256 string
	size   int64
}

var assets = map[string]asset{
	"darwin/arm64":  {"typst-aarch64-apple-darwin.tar.xz", "48f62ed034aa3a7978309579ac6ca00045e2ef0da73114e8af27cfd8e74dc05a", 14438168},
	"darwin/amd64":  {"typst-x86_64-apple-darwin.tar.xz", "7f9fdd9584866245de9a79e0add8f9236fae6f40a8a45e2c4771ccc14db4e0fa", 15635600},
	"windows/amd64": {"typst-x86_64-pc-windows-msvc.zip", "19ce3551153c2fe7ee9fa2f95208310c8f4d3209fedb699e0333faf8913f6736", 22463684},
	"windows/arm64": {"typst-aarch64-pc-windows-msvc.zip", "4ab28e1b71ec3184d38d580ab797f499b6770d952b6b19167be5cea5c2662e14", 21246627},
	"linux/amd64":   {"typst-x86_64-unknown-linux-musl.tar.xz", "a6d077d0a95eed5a2eba715b2dae06be954f624ccbf85758a03f389ded33118c", 17462992},
	"linux/arm64":   {"typst-aarch64-unknown-linux-musl.tar.xz", "5aa8d74a3d906e60ea12a66ac2f37f8eef1b14cbad7182a745e393a10c23dcee", 16216812},
}

// maxBinarySize bounds the unpacked executable (the real ones are under 60 MB).
const maxBinarySize = 200 << 20

// DownloadSize is the size of the archive Install fetches on a platform; ok is
// false when there is none.
func DownloadSize(goos, goarch string) (size int64, ok bool) {
	a, ok := assets[goos+"/"+goarch]
	return a.size, ok
}

// ManagedPath is where Install puts the executable.
func ManagedPath(dataDir string) string {
	return filepath.Join(dataDir, "tools", "typst-"+Version, exeName())
}

func exeName() string {
	if runtime.GOOS == "windows" {
		return "typst.exe"
	}
	return "typst"
}

// Installer downloads the pinned typst release into an app data directory.
// Only Dir is required; the other fields exist for progress and tests.
type Installer struct {
	Dir      string
	Client   *http.Client
	BaseURL  string
	Progress func(done, total int64)

	asset     *asset // overrides the table
	maxBinary int64  // overrides maxBinarySize
}

// Install returns the managed binary, downloading it first when it is missing
// or does not run. The checksum is verified before anything is unpacked, the
// only path written from the archive's content is ManagedPath, and it appears
// there by rename after it has answered --version: a failed or cancelled run
// leaves nothing behind, and concurrent runs cannot see each other's halves.
func (in *Installer) Install(ctx context.Context) (Binary, error) {
	var a asset
	if in.asset != nil {
		a = *in.asset
	} else {
		var ok bool
		if a, ok = assets[runtime.GOOS+"/"+runtime.GOARCH]; !ok {
			return Binary{}, i18n.NewError("typst.installUnsupported")
		}
	}
	dest := ManagedPath(in.Dir)
	if b, err := probe(dest); err == nil {
		return b, nil
	}
	tools := filepath.Dir(filepath.Dir(dest))
	if err := os.MkdirAll(tools, 0o755); err != nil {
		return Binary{}, i18n.NewError("typst.installWrite", err)
	}
	removeStale(tools)

	archive, err := os.CreateTemp(tools, partPrefix+"*")
	if err != nil {
		return Binary{}, i18n.NewError("typst.installWrite", err)
	}
	defer func() {
		archive.Close()
		os.Remove(archive.Name())
	}()
	if err := in.download(ctx, a, archive); err != nil {
		if ctx.Err() != nil {
			return Binary{}, ctx.Err()
		}
		return Binary{}, err
	}

	// The unpacked file keeps the extension Windows needs to run it.
	bin, err := os.CreateTemp(tools, partPrefix+"*-"+exeName())
	if err != nil {
		return Binary{}, i18n.NewError("typst.installWrite", err)
	}
	defer func() {
		bin.Close()
		os.Remove(bin.Name()) // a no-op after the rename
	}()
	limit := in.maxBinary
	if limit <= 0 {
		limit = maxBinarySize
	}
	if err := unpack(ctx, a, archive, bin, limit); err != nil {
		if ctx.Err() != nil {
			return Binary{}, ctx.Err()
		}
		return Binary{}, i18n.NewError("typst.installArchive", err)
	}
	if err := errors.Join(bin.Chmod(0o755), bin.Sync(), bin.Close()); err != nil {
		return Binary{}, i18n.NewError("typst.installWrite", err)
	}
	b, err := probe(bin.Name())
	if err != nil {
		return Binary{}, err
	}
	if err := ctx.Err(); err != nil {
		return Binary{}, err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return Binary{}, i18n.NewError("typst.installWrite", err)
	}
	if err := os.Rename(bin.Name(), dest); err != nil {
		// Windows cannot replace a running program: another run got there first.
		if other, perr := probe(dest); perr == nil {
			return other, nil
		}
		return Binary{}, i18n.NewError("typst.installWrite", err)
	}
	b.Path = dest
	old, _ := filepath.Glob(filepath.Join(globEscape(tools), "typst-*"))
	for _, d := range old { // of older app versions
		if d != filepath.Dir(dest) {
			_ = os.RemoveAll(d)
		}
	}
	return b, nil
}

const partPrefix = ".part-"

// removeStale deletes what a killed process left. Young files may belong to a
// run that is still going.
func removeStale(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, partPrefix+"*"))
	for _, p := range old {
		if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) > time.Hour {
			os.Remove(p)
		}
	}
}

// httpsOnly is the default client: GitHub redirects release downloads to its
// file host, and no hop may leave HTTPS.
var httpsOnly = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" || len(via) >= 10 {
		return fmt.Errorf("redirect refused: %s", req.URL.Redacted())
	}
	return nil
}}

// download writes the archive to dst and verifies its size and checksum.
func (in *Installer) download(ctx context.Context, a asset, dst *os.File) error {
	client, base := in.Client, in.BaseURL
	if client == nil {
		client = httpsOnly
	}
	if base == "" {
		base = releaseURL
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(base, "/")+"/v"+Version+"/"+a.name, nil)
	if err != nil {
		return i18n.NewError("typst.installDownload", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return i18n.NewError("typst.installDownload", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return i18n.NewError("typst.installDownload", "HTTP "+resp.Status)
	}
	sum := sha256.New()
	w := &progressWriter{w: io.MultiWriter(dst, sum), total: a.size, report: in.Progress}
	// One byte past the limit is enough to know the file is too long.
	n, err := io.Copy(w, io.LimitReader(resp.Body, a.size+1))
	if err != nil {
		return i18n.NewError("typst.installDownload", err)
	}
	if n != a.size || hex.EncodeToString(sum.Sum(nil)) != a.sha256 {
		return i18n.NewError("typst.installChecksum")
	}
	return nil
}

type progressWriter struct {
	w           io.Writer
	done, total int64
	report      func(done, total int64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.done += int64(n)
	if p.report != nil {
		p.report(p.done, p.total)
	}
	return n, err
}

// unpack copies the typst executable out of the archive into dst. Entry names
// are only compared, never used as paths.
func unpack(ctx context.Context, a asset, archive *os.File, dst io.Writer, limit int64) error {
	copyOut := func(r io.Reader) error {
		n, err := io.Copy(dst, io.LimitReader(ctxReader{ctx, r}, limit+1))
		if err == nil && n > limit {
			err = errors.New("executable exceeds the size limit")
		}
		return err
	}
	missing := errors.New("no typst executable in the archive")
	if strings.HasSuffix(a.name, ".zip") {
		st, err := archive.Stat()
		if err != nil {
			return err
		}
		zr, err := zip.NewReader(archive, st.Size())
		if err != nil {
			return err
		}
		for _, f := range zr.File {
			if path.Base(f.Name) != exeName() || !f.Mode().IsRegular() {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return err
			}
			defer rc.Close()
			return copyOut(rc)
		}
		return missing
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	xr, err := xz.NewReader(archive)
	if err != nil {
		return err
	}
	// The bound covers the entries skipped on the way, too.
	tr := tar.NewReader(io.LimitReader(ctxReader{ctx, xr}, limit+(10<<20)))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return missing
		}
		if err != nil {
			return err
		}
		if path.Base(h.Name) == exeName() && h.Typeflag == tar.TypeReg {
			return copyOut(tr)
		}
	}
}

// ctxReader stops unpacking when the call is cancelled.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
