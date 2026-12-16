package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// DataService serves Settings → Veri: export, import, reset and the data
// folder. Imports and resets cannot swap the open database, so they are
// staged and applied by backup.ApplyPending at the next launch; the UI asks
// the user to quit the app afterwards.
type DataService struct {
	store   *store.Store
	dataDir string
	version string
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

// ExportBackup asks where to save, then writes the zip (database copy,
// profile.yaml, applications folder; never API keys).
func (s *DataService) ExportBackup(ctx context.Context) (ExportResult, error) {
	app := application.Get()
	if app == nil {
		return ExportResult{}, errors.New("uygulama hazır değil")
	}
	dest, err := app.Dialog.SaveFile().
		SetMessage("Vardiya yedeğini kaydet").
		SetFilename("vardiya-yedek-"+time.Now().Format("2006-01-02")+".zip").
		AddFilter("Zip arşivi", "*.zip").
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return ExportResult{}, err
	}
	if dest == "" {
		return ExportResult{}, nil
	}
	if filepath.Ext(dest) != ".zip" {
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
		return ImportPreview{}, errors.New("uygulama hazır değil")
	}
	p, err := app.Dialog.OpenFile().
		SetTitle("Vardiya yedeğini seç").
		AddFilter("Zip arşivi", "*.zip").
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
		return PendingResult{}, fmt.Errorf("otomatik yedek alınamadı, içe aktarma iptal: %w", err)
	}
	if _, err := backup.StageImport(path, s.dataDir); err != nil {
		return PendingResult{}, err
	}
	return PendingResult{PreBackup: pre}, nil
}

// ResetDB takes an automatic backup, then stages a database reset (jobs,
// settings, providers). The profile and applications folder are kept.
func (s *DataService) ResetDB(ctx context.Context) (PendingResult, error) {
	pre, err := backup.PreBackup(ctx, s.store.DB(), s.dataDir, s.version, "pre-reset")
	if err != nil {
		return PendingResult{}, fmt.Errorf("otomatik yedek alınamadı, sıfırlama iptal: %w", err)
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
