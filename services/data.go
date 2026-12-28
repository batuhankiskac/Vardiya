package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

const (
	// settingAutoBackupHours is the scheduled backup interval in hours:
	// 0 = off, 24 = daily, 168 = weekly.
	settingAutoBackupHours = "data.auto_backup_hours"
	// settingLastAutoBackup is when the scheduler last wrote an auto backup
	// (model.TimeFormat).
	settingLastAutoBackup = "data.last_auto_backup"
	// autoBackupCheckInterval is how often the scheduler checks if a backup
	// is due while the app runs.
	autoBackupCheckInterval = 10 * time.Minute
	// autoBackupKeep is how many auto-*.zip archives are kept.
	autoBackupKeep = 10
)

// AutoBackupDue reports whether a scheduled backup should run now for the
// stored interval in hours and the last run timestamp. 0 disables backups;
// a never-run or unreadable timestamp is due as soon as backups are enabled.
func AutoBackupDue(last string, hours int, now time.Time) bool {
	if hours <= 0 {
		return false
	}
	t := model.ParseTime(last)
	if t.IsZero() || t.After(now) { // in the future: saved while the clock was wrong
		return true
	}
	// Some slack: an app that is opened for a few minutes, a little earlier than
	// the day before, would skip every second day.
	return !now.Before(t.Add(time.Duration(hours)*time.Hour - 30*time.Minute))
}

func validAutoBackupHours(hours int) bool {
	return hours == 0 || hours == 24 || hours == 168
}

// AutoBackupInfo is the scheduled backup setting and last run shown in the
// Veri section.
type AutoBackupInfo struct {
	Hours int    `json:"hours"`
	Last  string `json:"last"`  // model.TimeFormat or "" when never run
	Error string `json:"error"` // why the last try failed, "" when it worked
}

// DataService serves Settings → Veri: export, import, reset and the data
// folder. Imports and resets cannot swap the open database, so they are
// staged and applied by backup.ApplyPending at the next launch; the UI asks
// the user to quit the app afterwards.
type DataService struct {
	store   *store.Store
	dataDir string
	version string
	autoErr atomic.Value // string: why the last automatic backup failed
}

// NewDataService binds the service.
func NewDataService(st *store.Store, dataDir, version string) *DataService {
	return &DataService{store: st, dataDir: dataDir, version: version}
}

// ExportResult is the outcome of "Dışa aktar". Path is empty when the user cancelled.
type ExportResult struct {
	Path         string `json:"path"`
	Bytes        int64  `json:"bytes"`
	Jobs         int    `json:"jobs"`
	HasProfile   bool   `json:"hasProfile"`
	Applications int    `json:"applications"`
}

// ImportPreview describes a chosen archive before the user confirms. Path is
// empty when the user cancelled the file dialog.
type ImportPreview struct {
	Path         string `json:"path"`
	CreatedAt    string `json:"createdAt"`
	AppVersion   string `json:"appVersion"`
	Jobs         int    `json:"jobs"`
	HasProfile   bool   `json:"hasProfile"`
	Applications int    `json:"applications"`
	Bytes        int64  `json:"bytes"`
}

// PendingResult is returned by ApplyImport and ResetDB.
type PendingResult struct {
	PreBackup string `json:"preBackup"` // automatic safety backup taken first
}

// DataInfo is the summary shown in the Veri section.
type DataInfo struct {
	Dir     string   `json:"dir"`
	Backups []string `json:"backups"`
	Pending bool     `json:"pending"` // an import/reset waits for the next launch
}

// Info returns the data folder, automatic backups and pending state.
func (s *DataService) Info() DataInfo {
	b := backup.ListBackups(s.dataDir)
	if b == nil {
		b = []string{}
	}
	return DataInfo{Dir: s.dataDir, Backups: b, Pending: backup.HasPending(s.dataDir)}
}

// ServiceStartup runs the scheduled auto-backup check shortly after launch
// and then periodically while the app runs; the loop ends with ctx.
func (s *DataService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go func() {
		select {
		case <-time.After(10 * time.Second):
		case <-ctx.Done():
			return
		}
		tick := time.NewTicker(autoBackupCheckInterval)
		defer tick.Stop()
		for {
			if err := s.runAutoBackup(ctx, time.Now()); err == nil {
				s.autoErr.Store("")
			} else if !errors.Is(err, context.Canceled) {
				slog.Warn("auto backup", "err", err)
				s.autoErr.Store(err.Error()) // kept in memory: a full disk takes no setting either
			}
			select {
			case <-tick.C:
			case <-ctx.Done():
				return
			}
		}
	}()
	return nil
}

func (s *DataService) autoBackupHours(ctx context.Context) (int, error) {
	v, err := s.store.GetSetting(ctx, settingAutoBackupHours)
	if errors.Is(err, store.ErrNoSetting) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(v)
	if err != nil || !validAutoBackupHours(n) {
		return 0, nil
	}
	return n, nil
}

// GetAutoBackupInfo returns the scheduled interval and last auto backup time.
func (s *DataService) GetAutoBackupInfo(ctx context.Context) (AutoBackupInfo, error) {
	hours, err := s.autoBackupHours(ctx)
	if err != nil {
		return AutoBackupInfo{}, err
	}
	last, err := s.store.GetSetting(ctx, settingLastAutoBackup)
	if errors.Is(err, store.ErrNoSetting) {
		last, err = "", nil
	}
	if err != nil {
		return AutoBackupInfo{}, err
	}
	failed, _ := s.autoErr.Load().(string)
	return AutoBackupInfo{Hours: hours, Last: last, Error: failed}, nil
}

// SetAutoBackupHours sets the scheduled backup interval: 0 (off), 24
// (daily) or 168 (weekly).
func (s *DataService) SetAutoBackupHours(ctx context.Context, hours int) error {
	if !validAutoBackupHours(hours) {
		return i18n.NewError("svc.autoBackupIntervalMustBe")
	}
	return s.store.SetSetting(ctx, settingAutoBackupHours, strconv.Itoa(hours))
}

// runAutoBackup writes one auto backup when the configured interval is due,
// prunes old auto backups and records the run time.
func (s *DataService) runAutoBackup(ctx context.Context, now time.Time) error {
	info, err := s.GetAutoBackupInfo(ctx)
	if err != nil {
		return err
	}
	if !AutoBackupDue(info.Last, info.Hours, now) {
		return nil
	}
	if _, err := backup.PreBackup(ctx, s.store.DB(), s.dataDir, s.version, "auto"); err != nil {
		return err
	}
	if err := s.store.SetSetting(ctx, settingLastAutoBackup, model.FormatTime(now)); err != nil {
		return err
	}
	return backup.PruneAutoBackups(s.dataDir, autoBackupKeep)
}

// ExportJobsCSV asks where to save, then writes every job as UTF-8 CSV
// (notlar ve eşleştirme puanı dahil).
func (s *DataService) ExportJobsCSV(ctx context.Context) (ExportResult, error) {
	app := application.Get()
	if app == nil {
		return ExportResult{}, i18n.NewError("svc.theAppIsNotReady")
	}
	dest, err := app.Dialog.SaveFile().
		SetMessage(i18n.L("svc.saveCSV")).
		SetFilename("vardiya-ilanlari-"+time.Now().Format("2006-01-02")+".csv").
		AddFilter("CSV", "*.csv").
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return ExportResult{}, err
	}
	if dest == "" {
		return ExportResult{}, nil
	}
	if !strings.EqualFold(filepath.Ext(dest), ".csv") {
		dest += ".csv"
	}
	var buf bytes.Buffer
	n, err := s.store.JobsCSV(ctx, &buf)
	if err != nil {
		return ExportResult{}, err
	}
	if err := os.WriteFile(dest, buf.Bytes(), 0o644); err != nil {
		return ExportResult{}, err
	}
	return ExportResult{Path: dest, Bytes: int64(buf.Len()), Jobs: n}, nil
}

// ExportBackup asks where to save, then writes the zip (database copy,
// profile.yaml, profile variants, sources/*.yaml, applications folder; never
// API keys).
func (s *DataService) ExportBackup(ctx context.Context) (ExportResult, error) {
	app := application.Get()
	if app == nil {
		return ExportResult{}, i18n.NewError("svc.theAppIsNotReady")
	}
	dest, err := app.Dialog.SaveFile().
		SetMessage(i18n.L("svc.saveBackup")).
		SetFilename("vardiya-yedek-"+time.Now().Format("2006-01-02")+".zip").
		AddFilter(i18n.L("svc.zipArchive"), "*.zip").
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return ExportResult{}, err
	}
	if dest == "" {
		return ExportResult{}, nil
	}
	if !strings.EqualFold(filepath.Ext(dest), ".zip") {
		dest += ".zip"
	}
	m, err := backup.Export(ctx, s.store.DB(), s.dataDir, s.version, dest)
	if err != nil {
		return ExportResult{}, err
	}
	return ExportResult{Path: dest, Bytes: m.Bytes, Jobs: m.Jobs, HasProfile: m.HasProfile, Applications: m.Applications}, nil
}

// PickImport asks for a zip and validates it without changing anything.
func (s *DataService) PickImport(ctx context.Context) (ImportPreview, error) {
	app := application.Get()
	if app == nil {
		return ImportPreview{}, i18n.NewError("svc.theAppIsNotReady")
	}
	p, err := app.Dialog.OpenFile().
		SetTitle(i18n.L("svc.chooseBackup")).
		AddFilter(i18n.L("svc.zipArchive"), "*.zip").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		PromptForSingleSelection()
	if err != nil {
		return ImportPreview{}, err
	}
	if p == "" {
		return ImportPreview{}, nil
	}
	m, err := backup.Inspect(p)
	if err != nil {
		return ImportPreview{}, err
	}
	return ImportPreview{Path: p, CreatedAt: m.CreatedAt, AppVersion: m.AppVersion, Jobs: m.Jobs, HasProfile: m.HasProfile, Applications: m.Applications, Bytes: m.Bytes}, nil
}

// ApplyImport takes an automatic backup of the current data, then stages the
// archive. The swap happens at the next launch.
func (s *DataService) ApplyImport(ctx context.Context, path string) (PendingResult, error) {
	if _, err := backup.Inspect(path); err != nil {
		return PendingResult{}, err
	}
	pre, err := backup.PreBackup(ctx, s.store.DB(), s.dataDir, s.version, "pre-import")
	if err != nil {
		return PendingResult{}, fmt.Errorf(i18n.L("svc.couldNotTakeAnAutomatic"), err)
	}
	if _, err := backup.StageImport(path, s.dataDir); err != nil {
		return PendingResult{}, err
	}
	return PendingResult{PreBackup: pre}, nil
}

// ResetDB takes an automatic backup, then stages a database reset (jobs,
// settings, providers). The profile — including profile.active and the named
// variants — and the applications folder are kept.
func (s *DataService) ResetDB(ctx context.Context) (PendingResult, error) {
	pre, err := backup.PreBackup(ctx, s.store.DB(), s.dataDir, s.version, "pre-reset")
	if err != nil {
		return PendingResult{}, fmt.Errorf(i18n.L("svc.couldNotTakeAnAutomatic2"), err)
	}
	if err := backup.StageReset(s.dataDir); err != nil {
		return PendingResult{}, err
	}
	return PendingResult{PreBackup: pre}, nil
}

// CancelPending drops a staged import or reset.
func (s *DataService) CancelPending() error { return backup.CancelPending(s.dataDir) }

// OpenDataFolder shows the data directory in the file manager.
func (s *DataService) OpenDataFolder() error {
	return openFolder(s.dataDir)
}

// OpenBackupsFolder shows the automatic backups directory.
func (s *DataService) OpenBackupsFolder() error {
	dir := filepath.Join(s.dataDir, backup.BackupsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return openFolder(dir)
}

// Quit closes the app (used after a staged import or reset).
func (s *DataService) Quit() {
	if app := application.Get(); app != nil {
		app.Quit()
	}
}

func openFolder(dir string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dir)
	case "windows":
		cmd = exec.Command("explorer", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // explorer exits non-zero on success; only reap the process
	return nil
}
