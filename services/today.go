package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/autopilot"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// TodayService serves the "Bugün" screen and the weekly digest export.
type TodayService struct {
	store  *store.Store
	runner *autopilot.Runner
}

// NewTodayService binds the service.
func NewTodayService(st *store.Store, r *autopilot.Runner) *TodayService {
	return &TodayService{store: st, runner: r}
}

// Get assembles the Bugün screen.
func (s *TodayService) Get(ctx context.Context) (autopilot.Today, error) {
	var prof *profile.Profile
	var perr error
	if s.runner.Profile != nil {
		prof, perr = s.runner.Profile() // without a profile only the scoring offer is missing
	}
	t, err := autopilot.BuildToday(ctx, s.store, prof, s.runner.Status(ctx), time.Now())
	t.ProfileUnreadable = perr != nil
	return t, err
}

// DigestExport is the outcome of "Haftalık özet". Path is empty when the user cancelled.
type DigestExport struct {
	Path  string `json:"path"`
	Bytes int    `json:"bytes"`
}

// ExportDigest builds the weekly digest and writes it where the user chooses.
// format is "md" or "html". Nothing is sent anywhere.
func (s *TodayService) ExportDigest(ctx context.Context, format string) (DigestExport, error) {
	if format != "md" && format != "html" {
		return DigestExport{}, i18n.NewError("svc.formatMustBeMdOr")
	}
	app := application.Get()
	if app == nil {
		return DigestExport{}, i18n.NewError("svc.theAppIsNotReady")
	}
	now := time.Now()
	d, err := autopilot.BuildDigest(ctx, s.store, match.LoadSettings(ctx, s.store).Threshold, now)
	if err != nil {
		return DigestExport{}, err
	}
	dlg := app.Dialog.SaveFile().
		SetMessage(i18n.L("svc.saveDigest")).
		SetFilename("vardiya-haftalik-ozet-" + now.Format("2006-01-02") + "." + format).
		CanCreateDirectories(true)
	if format == "md" {
		dlg = dlg.AddFilter("Markdown", "*.md")
	} else {
		dlg = dlg.AddFilter("HTML", "*.html")
	}
	dest, err := dlg.PromptForSingleSelection()
	if err != nil {
		return DigestExport{}, err
	}
	if dest == "" {
		return DigestExport{}, nil
	}
	if !strings.EqualFold(filepath.Ext(dest), "."+format) {
		dest += "." + format
	}
	body := d.Markdown()
	if format == "html" {
		body = d.HTML()
	}
	if err := os.WriteFile(dest, []byte(body), 0o644); err != nil {
		return DigestExport{}, err
	}
	return DigestExport{Path: dest, Bytes: len(body)}, nil
}
