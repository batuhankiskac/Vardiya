// Package backup exports and restores the user's local data as one zip.
//
// What goes in (an explicit allowlist, nothing else is ever read):
//   - manifest.json    format, app version, schema version, timestamps
//   - vardiya.db       a consistent copy made with VACUUM INTO (never the live
//     file plus -wal/-shm, which could be torn)
//   - profile.yaml     the master profile, when present
//   - profile.active   the active variant pointer, when valid
//   - profile.ids      the IDs of deleted profile entries, when present
//   - profiles/*.yaml  named profile variants, when present
//   - sources/*.yaml   the user's declarative source files, when present
//   - applications/**  generated application files, when present
//
// API keys live in the OS keychain and are not part of the data dir, and the
// allowlist keeps stray files (profile.yaml.bak, variant .bak files, env
// files, logs, earlier backups) out as well. A restore cannot replace the open
// database in place, so Stage* only prepares <dataDir>/pending and
// ApplyPending (called by main before the database is opened) performs the
// swap at the next launch.
package backup

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"modernc.org/sqlite"

	"github.com/batuhankiskac/vardiya/internal/fsx"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

const (
	// FormatVersion is bumped when the zip layout changes incompatibly.
	FormatVersion = 1

	manifestName    = "manifest.json"
	dbName          = "vardiya.db"
	profileName     = profile.FileName
	pointerName     = profile.PointerFileName
	idsName         = profile.RetiredFileName
	profilesDir     = profile.VariantsDirName
	sourcesDir      = "sources"
	appsDir         = "applications"
	maxPointerBytes = 256

	// BackupsDir holds automatic pre-import / pre-reset backups inside the data dir.
	BackupsDir   = "backups"
	pendingDir   = "pending"
	exportPrefix = ".export-" // the working folder of a backup
	resetFlag    = "pending-reset"

	maxEntryBytes = 4 << 30 // one extracted file
	maxTotalBytes = 8 << 30 // whole archive, uncompressed
	maxEntries    = 100_000 // zip-bomb guard
	dirPerm       = 0o755
	filePerm      = 0o644
)

// Manifest describes an archive. It is the first thing shown when importing.
type Manifest struct {
	Format        int    `json:"format"`
	App           string `json:"app"`
	AppVersion    string `json:"appVersion"`
	SchemaVersion int    `json:"schemaVersion"`
	CreatedAt     string `json:"createdAt"`
	HasProfile    bool   `json:"hasProfile"`
	Applications  int    `json:"applications"` // files under applications/
	Sources       int    `json:"sources"`      // files under sources/ (0 in older archives)
	Jobs          int    `json:"jobs"`         // rows in the exported jobs table
	Bytes         int64  `json:"bytes"`        // archive size on disk (filled by Inspect)
}

// Export writes the archive for dataDir to dest. db is the live database.
func Export(ctx context.Context, db *sql.DB, dataDir, appVersion, dest string) (Manifest, error) {
	return export(ctx, db, dataDir, appVersion, dest, false)
}

// export writes the archive; with raw a damaged database is copied as it is.
func export(ctx context.Context, db *sql.DB, dataDir, appVersion, dest string, raw bool) (Manifest, error) {
	tmp, err := os.MkdirTemp(dataDir, exportPrefix)
	if err != nil {
		return Manifest{}, err
	}
	defer fsx.RemoveAll(tmp)

	snap := filepath.Join(tmp, dbName)
	if _, err := db.ExecContext(ctx, "VACUUM INTO "+sqlQuote(snap)); err != nil && raw && damaged(err) {
		_, _ = db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
		if err := copyFile(filepath.Join(dataDir, dbName), snap); err != nil {
			return Manifest{}, err
		}
	} else if err != nil {
		return Manifest{}, fmt.Errorf(i18n.L("backup.couldNotCopyTheDatabase"), err)
	}
	m := Manifest{Format: FormatVersion, App: "vardiya", AppVersion: appVersion, CreatedAt: time.Now().UTC().Format("2006-01-02T15:04:05Z")}
	m.SchemaVersion, m.Jobs = snapshotInfo(ctx, snap)

	out, err := os.Create(dest + ".part")
	if err != nil {
		return Manifest{}, err
	}
	self, err := out.Stat()
	if err != nil {
		out.Close()
		return Manifest{}, err
	}
	zw := zip.NewWriter(out)
	fail := func(err error) (Manifest, error) {
		zw.Close()
		out.Close()
		fsx.Remove(dest + ".part")
		return Manifest{}, err
	}

	if err := addFile(zw, dbName, snap); err != nil {
		return fail(err)
	}
	if p := followLink(filepath.Join(dataDir, profileName)); isRegular(p) {
		if err := addFile(zw, profileName, p); err != nil {
			return fail(err)
		}
		m.HasProfile = true
	}
	if p := filepath.Join(dataDir, pointerName); isRegular(p) {
		if b, err := fsx.ReadFile(p); err == nil && len(b) <= maxPointerBytes && validPointerContent(b) {
			if err := addFile(zw, pointerName, p); err != nil {
				return fail(err)
			}
		}
	}
	if p := filepath.Join(dataDir, idsName); isRegular(p) {
		if err := addFile(zw, idsName, p); err != nil {
			return fail(err)
		}
	}
	variantsRoot := filepath.Join(dataDir, profilesDir)
	if st, err := os.Stat(variantsRoot); err == nil && st.IsDir() {
		entries, err := os.ReadDir(variantsRoot)
		if err != nil {
			return fail(err)
		}
		for _, e := range entries {
			if !savedVariant(variantsRoot, e) {
				continue
			}
			p, entry := followLink(filepath.Join(variantsRoot, e.Name())), profilesDir+"/"+e.Name()
			// A file can be deleted while the backup runs.
			if err := addFile(zw, entry, p); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fail(err)
			}
		}
	}
	// User declarative sources: the same files the loader reads at startup
	// (regular, not hidden, .yaml/.yml). Anything else in the folder stays out.
	sourcesRoot := filepath.Join(dataDir, sourcesDir)
	if st, err := os.Stat(sourcesRoot); err == nil && st.IsDir() {
		entries, err := os.ReadDir(sourcesRoot)
		if err != nil {
			return fail(err)
		}
		for _, e := range entries {
			if !savedSource(sourcesRoot, e) {
				continue
			}
			name := e.Name()
			entry := sourcesDir + "/" + name
			// A file can be deleted while the backup runs.
			if err := addFile(zw, entry, filepath.Join(sourcesRoot, name)); err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return fail(err)
			}
			m.Sources++
		}
	}
	root := followLink(filepath.Join(dataDir, appsDir))
	if st, err := os.Stat(root); err == nil && st.IsDir() {
		used := map[string]bool{}
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if errors.Is(err, os.ErrNotExist) {
				return nil // deleted while the backup runs
			}
			if err != nil {
				return err
			}
			if !d.Type().IsRegular() { // skips symlinks, sockets, directories
				return nil
			}
			// Saved into the applications folder, the backup would pack itself.
			if st, err := d.Info(); err == nil && os.SameFile(st, self) {
				return nil
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			rel = filepath.Join(appsDir, rel)
			// safeName refuses these characters on import, and Windows cannot
			// store them: a backup must stay readable by the app itself.
			name := strings.NewReplacer(":", "_", `\`, "_").Replace(filepath.ToSlash(rel))
			for used[name] {
				name = path.Join(path.Dir(name), "_"+path.Base(name))
			}
			used[name] = true
			if err := addFile(zw, name, p); !errors.Is(err, os.ErrNotExist) {
				m.Applications++
				return err
			}
			return nil
		})
		if err != nil {
			return fail(err)
		}
	}
	mb, _ := json.MarshalIndent(m, "", "  ")
	w, err := zw.Create(manifestName)
	if err != nil {
		return fail(err)
	}
	if _, err := w.Write(mb); err != nil {
		return fail(err)
	}
	if err := zw.Close(); err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		fsx.Remove(dest + ".part")
		return Manifest{}, err
	}
	if err := fsx.Rename(dest+".part", dest); err != nil {
		fsx.Remove(dest + ".part")
		return Manifest{}, err
	}
	if st, err := os.Stat(dest); err == nil {
		m.Bytes = st.Size()
	}
	return m, nil
}

var preMu sync.Mutex

// PreBackup writes an automatic safety archive into <dataDir>/backups and
// returns its path. reason is a short ASCII tag ("pre-import", "pre-reset").
func PreBackup(ctx context.Context, db *sql.DB, dataDir, appVersion, reason string) (string, error) {
	preMu.Lock() // names have one second of resolution
	defer preMu.Unlock()
	dir := filepath.Join(dataDir, BackupsDir)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, fmt.Sprintf("%s-%s.zip", reason, time.Now().Format("20060102-150405")))
	// A damaged database must not stand in the way of its own repair. A
	// scheduled copy of it would only push out the good ones (PruneAutoBackups).
	if _, err := export(ctx, db, dataDir, appVersion, dest, reason != "auto"); err != nil {
		return "", err
	}
	return dest, nil
}

// Inspect validates an archive without extracting it and returns its manifest.
func Inspect(zipPath string) (Manifest, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return Manifest{}, fmt.Errorf(i18n.L("backup.couldNotOpenTheZip"), err)
	}
	defer zr.Close()
	m, _, err := inspectReader(&zr.Reader)
	if err != nil {
		return m, err
	}
	if st, err := os.Stat(zipPath); err == nil {
		m.Bytes = st.Size()
	}
	return m, nil
}

// safeName reports whether an archive entry name is one of the allowed
// locations and cannot escape the destination directory.
func safeName(name string) bool {
	if name == "" || strings.Contains(name, `\`) || path.IsAbs(name) || strings.Contains(name, ":") {
		return false
	}
	if path.Clean(name) != name {
		return false
	}
	switch name {
	case manifestName, dbName, profileName, pointerName, idsName:
		return true
	}
	if strings.HasPrefix(name, appsDir+"/") {
		return !strings.HasSuffix(name, "/")
	}
	// User sources: one flat .yaml/.yml file, the same names the loader reads.
	if rest, ok := strings.CutPrefix(name, sourcesDir+"/"); ok {
		if rest == "" || strings.Contains(rest, "/") || strings.HasPrefix(rest, ".") {
			return false
		}
		ext := strings.ToLower(path.Ext(rest))
		return ext == ".yaml" || ext == ".yml"
	}
	rest, ok := strings.CutPrefix(name, profilesDir+"/")
	if !ok || strings.Contains(rest, "/") || strings.HasSuffix(rest, "/") {
		return false
	}
	slug, ok := strings.CutSuffix(rest, ".yaml")
	return ok && profile.IsVariantSlug(slug)
}

// validPointerContent accepts an empty pointer (main), "main", or a valid
// variant slug. The active pointer is plain text and must stay tiny.
func validPointerContent(b []byte) bool {
	slug := strings.TrimSpace(string(b))
	if slug == "" || slug == profile.DefaultVariant {
		return true
	}
	return profile.IsActiveSlug(slug)
}

func validatePointerEntry(f *zip.File) error {
	if f.UncompressedSize64 > maxPointerBytes {
		return i18n.NewError("backup.profilePointerIsTooLarge")
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, maxPointerBytes+1))
	if err != nil {
		return err
	}
	if len(b) > maxPointerBytes {
		return i18n.NewError("backup.profilePointerIsTooLarge")
	}
	if !validPointerContent(b) {
		return i18n.NewError("backup.invalidProfilePointer")
	}
	return nil
}

func inspectReader(zr *zip.Reader) (Manifest, *zip.File, error) {
	var m Manifest
	var manifest, db *zip.File
	if len(zr.File) > maxEntries {
		return m, nil, i18n.NewError("backup.theArchiveHasTooMany")
	}
	var total uint64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !safeName(f.Name) {
			return m, nil, i18n.NewError("backup.unexpectedFileInTheArchive", f.Name)
		}
		if f.UncompressedSize64 > maxEntryBytes {
			return m, nil, i18n.NewError("backup.isTooLarge", f.Name)
		}
		total += f.UncompressedSize64
		switch f.Name {
		case manifestName:
			manifest = f
		case dbName:
			db = f
		case pointerName:
			if err := validatePointerEntry(f); err != nil {
				return m, nil, err
			}
		}
	}
	if total > maxTotalBytes {
		return m, nil, i18n.NewError("backup.theArchiveIsTooLarge")
	}
	if manifest == nil || db == nil {
		return m, nil, i18n.NewError("backup.thisIsNotAVardiya")
	}
	rc, err := manifest.Open()
	if err != nil {
		return m, nil, err
	}
	defer rc.Close()
	if err := json.NewDecoder(io.LimitReader(rc, 1<<20)).Decode(&m); err != nil {
		return m, nil, fmt.Errorf(i18n.L("backup.couldNotReadTheManifest"), err)
	}
	if m.App != "vardiya" {
		return m, nil, i18n.NewError("backup.thisIsNotAVardiya2")
	}
	if m.Format != FormatVersion {
		return m, nil, i18n.NewError("backup.unsupportedBackupFormat", m.Format)
	}
	if m.SchemaVersion > store.KnownSchemaVersion() {
		return m, nil, i18n.NewError("backup.theBackupWasMadeBy")
	}
	return m, db, nil
}

const (
	partSuffix  = ".part"             // the import being unpacked
	clearedMark = ".variants-cleared" // in pending: the old variants are gone
)

// stageMu: two imports at once would unpack into each other's folder.
var stageMu sync.Mutex

// StageImport validates the archive, extracts it into <dataDir>/pending and
// checks the database copy. Nothing live is touched until ApplyPending runs
// at the next launch.
func StageImport(zipPath, dataDir string) (Manifest, error) {
	stageMu.Lock()
	defer stageMu.Unlock()
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return Manifest{}, fmt.Errorf(i18n.L("backup.couldNotOpenTheZip"), err)
	}
	defer zr.Close()
	m, _, err := inspectReader(&zr.Reader)
	if err != nil {
		return m, err
	}
	pending := filepath.Join(dataDir, pendingDir)
	// Unpacked under another name: a crash half way must not look like a staged
	// import, because ApplyPending would replace the live data with it.
	part := pending + partSuffix
	if err := fsx.RemoveAll(part); err != nil {
		return m, err
	}
	if err := os.MkdirAll(part, dirPerm); err != nil {
		return m, err
	}
	ok := false
	defer func() {
		if !ok {
			fsx.RemoveAll(part)
		}
	}()
	var written int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || f.Name == manifestName {
			continue
		}
		dst := filepath.Join(part, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(dst), dirPerm); err != nil {
			return m, err
		}
		n, err := extract(f, dst)
		if err != nil {
			return m, err
		}
		written += n
		if written > maxTotalBytes {
			return m, i18n.NewError("backup.theArchiveIsTooLarge")
		}
	}
	if err := checkDB(filepath.Join(part, dbName)); err != nil {
		return m, err
	}
	if err := keepMachine(filepath.Join(part, dbName), filepath.Join(dataDir, dbName)); err != nil {
		return m, err
	}
	// The import replaces a reset that was asked for earlier; ApplyPending would
	// run the reset first and throw the staged data away.
	if err := fsx.Remove(filepath.Join(dataDir, resetFlag)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return m, err
	}
	// Only now: a failed import leaves the one staged before it.
	if err := fsx.RemoveAll(pending); err != nil {
		return m, err
	}
	if err := fsx.Rename(part, pending); err != nil {
		return m, err
	}
	ok = true
	return m, nil
}

// StageReset schedules a database reset for the next launch. Only the
// database is dropped: profile.yaml, the active variant pointer, the named
// variants and the applications folder all stay (Settings → Veri promises
// the profile is kept).
func StageReset(dataDir string) error {
	stageMu.Lock()
	defer stageMu.Unlock()
	fsx.RemoveAll(filepath.Join(dataDir, pendingDir))
	return fsx.WriteFile(filepath.Join(dataDir, resetFlag), []byte("1"), filePerm)
}

// CancelPending drops any staged restore or reset.
func CancelPending(dataDir string) error {
	stageMu.Lock()
	defer stageMu.Unlock()
	fsx.Remove(filepath.Join(dataDir, resetFlag))
	return fsx.RemoveAll(filepath.Join(dataDir, pendingDir))
}

// HasPending reports whether a restore or reset waits for the next launch.
func HasPending(dataDir string) bool {
	if _, err := os.Stat(filepath.Join(dataDir, resetFlag)); err == nil {
		return true
	}
	_, err := os.Stat(filepath.Join(dataDir, pendingDir, dbName))
	return err == nil
}

// dropUnfinished removes what a backup leaves when the app stops in the middle
// of it: a copy of the whole database and the archive written so far.
func dropUnfinished(dataDir string) {
	for dir, left := range map[string]func(string) bool{
		dataDir:                            func(n string) bool { return strings.HasPrefix(n, exportPrefix) },
		filepath.Join(dataDir, BackupsDir): func(n string) bool { return strings.HasSuffix(n, ".zip"+partSuffix) },
	} {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if left(e.Name()) {
				_ = fsx.RemoveAll(filepath.Join(dir, e.Name()))
			}
		}
	}
}

// AppVersion is written into the archives ApplyPending makes; main sets it.
var AppVersion string

// ApplyPending performs a staged restore or reset. Call it before the
// database is opened. It returns "restore", "reset" or "" (nothing pending).
func ApplyPending(dataDir string) (string, error) {
	dropUnfinished(dataDir)
	dbPath := filepath.Join(dataDir, dbName)
	dropDB := func() error {
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if err := fsx.Remove(dbPath + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	}

	// The app went on working after the change was staged, maybe for days: the backup of
	// that moment does not hold what the user has written since. A run that repeats a
	// half-finished one saves again, for the same reason.
	save := func(reason string) error {
		if !isRegular(followLink(dbPath)) {
			return nil
		}
		db, err := sql.Open("sqlite", "file:"+store.URIPath(dbPath)+"?_pragma=busy_timeout(5000)")
		if err != nil {
			return err
		}
		defer db.Close()
		_, err = PreBackup(context.Background(), db, dataDir, AppVersion, reason)
		return err
	}

	flag := filepath.Join(dataDir, resetFlag)
	if _, err := os.Stat(flag); err == nil {
		if err := save("pre-reset"); err != nil {
			return "", err
		}
		if err := dropDB(); err != nil {
			return "", err
		}
		// BK-5: the reset drops only the database. The profile, profile.active
		// and profiles/*.yaml are kept, as the reset dialog promises.
		return "reset", fsx.Remove(flag)
	}

	if _, err := os.Stat(dbPath); errors.Is(err, os.ErrNotExist) && isRegular(dbPath+".moved") {
		if err := fsx.Rename(dbPath+".moved", dbPath); err != nil { // stopped inside movable
			return "", err
		}
	}
	pending := filepath.Join(dataDir, pendingDir)
	_ = fsx.RemoveAll(pending + partSuffix) // left by an interrupted import
	if _, err := os.Stat(filepath.Join(pending, dbName)); err != nil {
		return "", nil
	}
	// A damaged copy (power loss) must not replace the live database.
	if err := checkDB(filepath.Join(pending, dbName)); err != nil {
		return "", errors.Join(err, fsx.RemoveAll(pending))
	}
	// A locked database (Windows: another program has it open) must be noticed
	// before anything else is replaced.
	if _, err := os.Stat(dbPath); err == nil {
		if err := movable(dbPath); err != nil {
			return "", err
		}
	}
	if err := save("pre-import"); err != nil {
		return "", err
	}
	// The database moves last: while it is staged, a restore that failed half
	// way (a file open in another program) is finished at the next launch. So
	// every step before it must be safe to repeat.
	if p := filepath.Join(pending, profileName); isRegular(p) {
		if err := putBack(p, filepath.Join(dataDir, profileName)); err != nil {
			return "", err
		}
	}
	// Replace the whole variant state, including legacy backups that have no
	// variant entries: stale pointer/variant files from before the restore
	// must not linger next to the restored profile. Only once: a repeated run
	// must not delete the variants it already moved in.
	cleared := filepath.Join(pending, clearedMark)
	if !isRegular(cleared) {
		if err := removeVariants(dataDir); err != nil {
			return "", err
		}
		if err := fsx.WriteFile(cleared, nil, filePerm); err != nil {
			return "", err
		}
	}
	if p := filepath.Join(pending, pointerName); isRegular(p) {
		if err := fsx.Rename(p, filepath.Join(dataDir, pointerName)); err != nil {
			return "", err
		}
	}
	if p := filepath.Join(pending, idsName); isRegular(p) {
		if err := (profile.File{Path: filepath.Join(dataDir, profileName)}).RestoreRetired(p); err != nil {
			return "", err
		}
	}
	if st, err := os.Stat(filepath.Join(pending, profilesDir)); err == nil && st.IsDir() {
		// After a failed launch the user may have made a variant here.
		live := filepath.Join(dataDir, profilesDir)
		if err := keepOthers(live, filepath.Join(pending, profilesDir), savedVariant); err != nil {
			return "", err
		}
		if err := fsx.RemoveAll(live); err != nil {
			return "", err
		}
		if err := fsx.Rename(filepath.Join(pending, profilesDir), live); err != nil {
			return "", err
		}
	}
	if st, err := os.Stat(filepath.Join(pending, appsDir)); err == nil && st.IsDir() {
		if err := putBack(filepath.Join(pending, appsDir), filepath.Join(dataDir, appsDir)); err != nil {
			return "", err
		}
	}
	// User sources come back with the archive. An archive without a sources
	// folder (an older backup) leaves the live ones alone, like applications/.
	if st, err := os.Stat(filepath.Join(pending, sourcesDir)); err == nil && st.IsDir() {
		if err := keepOthers(filepath.Join(dataDir, sourcesDir), filepath.Join(pending, sourcesDir), savedSource); err != nil {
			return "", err
		}
		if err := putBack(filepath.Join(pending, sourcesDir), filepath.Join(dataDir, sourcesDir)); err != nil {
			return "", err
		}
	}
	if err := dropDB(); err != nil {
		return "", err
	}
	if err := fsx.Rename(filepath.Join(pending, dbName), dbPath); err != nil {
		return "", err
	}
	return "restore", fsx.RemoveAll(pending)
}

// putBack replaces live by the staged file or folder. When live is a link the
// user made (to Dropbox), what it points to is replaced, as a save does. That may
// be on another disk: it is copied, and the staged one stays for a repeated run.
func putBack(staged, live string) error {
	target := live
	if fi, err := os.Lstat(live); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		target = followLink(live)
		// A restore stopped half way has removed the folder the link points to.
		if to, err := os.Readlink(live); err == nil && target == live {
			if !filepath.IsAbs(to) {
				to = filepath.Join(filepath.Dir(live), to)
			}
			if st, err := os.Stat(filepath.Dir(to)); err == nil && st.IsDir() && !exists(to) {
				target = to
			}
		}
	}
	replace := func(from string) error {
		if !isRegular(from) { // a file is replaced in one step, a folder has to go first
			if err := fsx.RemoveAll(target); err != nil {
				return err
			}
		}
		return fsx.Rename(from, target)
	}
	if target == live {
		return replace(staged)
	}
	tmp := target + partSuffix
	if err := fsx.RemoveAll(tmp); err != nil {
		return err
	}
	var err error
	if isRegular(staged) {
		err = copyFile(staged, tmp)
	} else {
		err = os.CopyFS(tmp, os.DirFS(staged))
	}
	if err != nil {
		return err
	}
	return replace(tmp)
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// movable checks that the live database file can be replaced.
func movable(p string) error {
	if !isRegular(p) {
		return fmt.Errorf("%s is not a file", p)
	}
	f, err := os.OpenFile(p, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := fsx.Rename(p, p+".moved"); err != nil {
		return err
	}
	return fsx.Rename(p+".moved", p)
}

// savedVariant and savedSource report the files of profiles/ and sources/ a backup
// holds: those the app reads. The app reads a linked variant too.
func savedVariant(dir string, e fs.DirEntry) bool {
	return isRegular(followLink(filepath.Join(dir, e.Name()))) && safeName(profilesDir+"/"+e.Name())
}

func savedSource(_ string, e fs.DirEntry) bool {
	return e.Type().IsRegular() && safeName(sourcesDir+"/"+e.Name())
}

// oldVariant reports the copy a save leaves beside a variant; it goes with it.
func oldVariant(name string) bool {
	v, ok := strings.CutSuffix(name, ".bak")
	return ok && safeName(profilesDir+"/"+v)
}

// keepOthers copies what no backup holds (a source switched off by renaming, notes)
// from the live folder into the staged one that replaces it. It copies, so that nothing
// is lost with a restore that is given up.
func keepOthers(live, staged string, saved func(string, fs.DirEntry) bool) error {
	entries, err := os.ReadDir(live)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		from, to := filepath.Join(live, e.Name()), filepath.Join(staged, e.Name())
		if saved(live, e) || exists(to) || oldVariant(e.Name()) {
			continue
		}
		var err error
		switch {
		case e.Type()&os.ModeSymlink != 0:
			// Only the link goes when it cannot be made again, never what it points to.
			if target, err := os.Readlink(from); err == nil {
				_ = os.Symlink(target, to)
			}
		case e.IsDir():
			// Not under its own name before it is complete: a repeated run skips it.
			if err = fsx.RemoveAll(to + partSuffix); err == nil {
				if err = os.CopyFS(to+partSuffix, os.DirFS(from)); err == nil {
					err = fsx.Rename(to+partSuffix, to)
				}
			}
		case e.Type().IsRegular():
			if err = copyFile(from, to+partSuffix); err == nil {
				err = fsx.Rename(to+partSuffix, to)
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// removeVariants clears the active pointer and the named variants. Files the app does
// not read stay: no backup holds them.
func removeVariants(dataDir string) error {
	if err := fsx.Remove(filepath.Join(dataDir, pointerName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir := filepath.Join(dataDir, profilesDir)
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() { // of a link only the link goes
		return fsx.RemoveAll(dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	left := false
	for _, e := range entries {
		if !savedVariant(dir, e) && !oldVariant(e.Name()) {
			left = true
		} else if err := fsx.Remove(filepath.Join(dir, e.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if left {
		return nil
	}
	return fsx.RemoveAll(dir)
}

// checkDB opens the staged database read-only and verifies it is a Vardiya
// database that passes SQLite's integrity check.
func checkDB(p string) error {
	db, err := sql.Open("sqlite", "file:"+store.URIPath(p)+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var res string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&res); err != nil || res != "ok" {
		return i18n.NewError("backup.theDatabaseInTheBackup")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name IN ('jobs','schema_migrations','settings')`).Scan(&n); err != nil || n != 3 {
		return i18n.NewError("backup.theDatabaseInTheBackup2")
	}
	return nil
}

func snapshotInfo(ctx context.Context, p string) (schema, jobs int) {
	db, err := sql.Open("sqlite", "file:"+store.URIPath(p)+"?mode=ro")
	if err != nil {
		return 0, 0
	}
	defer db.Close()
	_ = db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&schema)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs`).Scan(&jobs)
	return schema, jobs
}

func addFile(zw *zip.Writer, name, src string) error {
	f, err := fsx.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	h, err := zip.FileInfoHeader(st)
	if err != nil {
		return err
	}
	h.Name = name
	h.Method = zip.Deflate
	w, err := zw.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, io.LimitReader(f, st.Size())) // a file that grows meanwhile has an end
	return err
}

func extract(f *zip.File, dst string) (int64, error) {
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, filePerm)
	if err != nil {
		return 0, err
	}
	// The declared size can lie in a crafted archive; cap the real copy.
	n, err := io.Copy(out, io.LimitReader(rc, maxEntryBytes+1))
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxEntryBytes {
		err = i18n.NewError("backup.isTooLarge", f.Name)
	}
	return n, err
}

// followLink is the target when the user linked p to another place.
func followLink(p string) string {
	if t, err := filepath.EvalSymlinks(p); err == nil {
		return t
	}
	return p
}

// damaged reports SQLITE_CORRUPT and SQLITE_NOTADB.
func damaged(err error) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && (e.Code()&0xff == 11 || e.Code()&0xff == 26)
}

func copyFile(src, dst string) error {
	in, err := fsx.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// keepMachine keeps what belongs to this machine in an imported database: the
// programs the app runs, and the address each stored API key is sent to. The
// archive may come from somebody else. A program this machine has no path for
// is detected again.
func keepMachine(staged, live string) error {
	open := func(p, mode string) (*sql.DB, error) {
		return sql.Open("sqlite", "file:"+store.URIPath(p)+"?mode="+mode)
	}
	type provider struct{ url, cli string }
	have, typst := map[string]provider{}, ""
	if isRegular(live) {
		db, err := open(live, "ro")
		if err != nil {
			return err
		}
		defer db.Close()
		// A damaged live database is what the import repairs: go on without it.
		if rows, err := db.Query(`SELECT id, base_url, cli_path FROM providers`); err == nil {
			defer rows.Close()
			for rows.Next() {
				var id string
				var p provider
				if rows.Scan(&id, &p.url, &p.cli) == nil {
					have[id] = p
				}
			}
		}
		_ = db.QueryRow(`SELECT value FROM settings WHERE key = '` + model.SettingTypstPath + `'`).Scan(&typst)
	}
	db, err := open(staged, "rw")
	if err != nil {
		return err
	}
	defer db.Close()
	var n int
	// The app creates neither; one in the archive could undo the changes below.
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type IN ('trigger', 'view')`).Scan(&n); err != nil {
		return err
	} else if n > 0 {
		return i18n.NewError("backup.theDatabaseInTheBackup2")
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND lower(name) = 'settings'`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		if _, err := db.Exec(`UPDATE settings SET value = ? WHERE key = '`+model.SettingTypstPath+`'`, typst); err != nil {
			return err
		}
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND lower(name) = 'providers'`).Scan(&n); err != nil || n == 0 {
		return err // older than the providers
	}
	// Names in SQL, and the names of keys on Windows, do not tell capitals apart.
	// The key store keeps the mailbox password under such a name.
	if _, err := db.Exec(`DELETE FROM providers WHERE id LIKE '` + model.KeyEmailIMAPPrefix + `%'`); err != nil {
		return err
	}
	if _, err := db.Exec(`UPDATE providers SET cli_path = ''`); err != nil {
		return err
	}
	for id, p := range have {
		if _, err := db.Exec(`UPDATE providers SET cli_path = ?, base_url = ? WHERE lower(id) = lower(?)`, p.cli, p.url, id); err != nil {
			return err
		}
	}
	return nil
}

func isRegular(p string) bool {
	st, err := fsx.Lstat(p)
	return err == nil && st.Mode().IsRegular()
}

func sqlQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// ListBackups returns the automatic backups, newest first.
func ListBackups(dataDir string) []string {
	matches, _ := filepath.Glob(filepath.Join(dataDir, BackupsDir, "*.zip"))
	sort.Sort(sort.Reverse(sort.StringSlice(matches)))
	return matches
}

// PruneAutoBackups removes the oldest auto-*.zip archives in <dataDir>/backups,
// keeping the newest keep files. Other reasons (pre-import, pre-reset) are
// never touched.
func PruneAutoBackups(dataDir string, keep int) error {
	if keep < 0 {
		keep = 0
	}
	matches, err := filepath.Glob(filepath.Join(dataDir, BackupsDir, "auto-*.zip"))
	if err != nil {
		return err
	}
	sort.Sort(sort.Reverse(sort.StringSlice(matches)))
	for i := keep; i < len(matches); i++ {
		if err := fsx.Remove(matches[i]); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
