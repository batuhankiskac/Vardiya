package services

import (
	"context"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/procutil"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/apply"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// EventApplyProgress carries ApplyProgress while a package is generated.
const EventApplyProgress = "apply:progress"

// ApplyProgress is one stage of a generation run.
type ApplyProgress struct {
	JobID int64  `json:"jobId"`
	Stage string `json:"stage"`
	Step  int    `json:"step"`
	Total int    `json:"total"`
}

// ApplyService serves the application package screen and the "Başvurular"
// list. It never submits anything: it prepares text and files and records
// what the user did.
type ApplyService struct {
	eng   *apply.Engine
	store *store.Store
	file  profile.File
	// installing holds one token: a second "install typst" call waits for the
	// first and then finds the finished copy.
	installing chan struct{}
	// Emit publishes progress events (set by main; nil in tests).
	Emit func(ApplyProgress)
}

// NewApplyService binds the service.
func NewApplyService(eng *apply.Engine, st *store.Store, f profile.File) *ApplyService {
	return &ApplyService{eng: eng, store: st, file: f, installing: make(chan struct{}, 1)}
}

// ApplyStatus tells the UI what is ready for package generation.
type ApplyStatus struct {
	TypstOK      bool   `json:"typstOk"`
	TypstPath    string `json:"typstPath"`
	TypstVersion string `json:"typstVersion"`
	TypstError   string `json:"typstError"`
	CustomPath   string `json:"customPath"`
	HasProfile   bool   `json:"hasProfile"`
	// ProfileUnreadable: profile.yaml is damaged, which is not the same as empty.
	ProfileUnreadable bool   `json:"profileUnreadable"`
	Entailment        bool   `json:"entailment"`
	InstallHint       string `json:"installHint"`
	// HasProvider: a provider is chosen for writing. Without one a package
	// holds the profile's own bullets (GenerateLocal).
	HasProvider bool `json:"hasProvider"`
	// CanInstall says InstallTypst has a build for this platform;
	// InstallSizeMB is its download size, rounded.
	CanInstall    bool `json:"canInstall"`
	InstallSizeMB int  `json:"installSizeMB"`
}

// Status reports typst, profile and settings.
func (s *ApplyService) Status(ctx context.Context) ApplyStatus {
	st := ApplyStatus{InstallHint: typst.InstallHint(), Entailment: true}
	if size, ok := typst.DownloadSize(runtime.GOOS, runtime.GOARCH); ok {
		st.CanInstall, st.InstallSizeMB = true, int((size+500_000)/1_000_000)
	}
	st.CustomPath, _ = s.store.GetSetting(ctx, model.SettingTypstPath)
	if v, err := s.store.GetSetting(ctx, apply.SettingEntailment); err == nil && v == "0" {
		st.Entailment = false
	}
	if bin, err := s.eng.Binary(ctx); err != nil {
		st.TypstError = err.Error()
	} else {
		st.TypstOK, st.TypstPath, st.TypstVersion = true, bin.Path, bin.Version
	}
	if p, err := s.file.Load(); err == nil {
		st.HasProfile = !p.Empty()
	} else {
		st.ProfileUnreadable = true
	}
	st.HasProvider = s.eng.HasProvider(ctx)
	return st
}

// SetTypstPath stores a custom typst binary path ("" = detect on PATH) and
// returns the resulting status.
func (s *ApplyService) SetTypstPath(ctx context.Context, path string) (ApplyStatus, error) {
	if err := s.store.SetSetting(ctx, model.SettingTypstPath, path); err != nil {
		return ApplyStatus{}, err
	}
	return s.Status(ctx), nil
}

// InstallTypst downloads the pinned typst release into the app data folder.
// It runs only on the user's click. A custom path that does not work is
// cleared, or it would keep hiding the installed copy.
func (s *ApplyService) InstallTypst(ctx context.Context) (ApplyStatus, error) {
	select {
	case s.installing <- struct{}{}:
		defer func() { <-s.installing }()
	case <-ctx.Done():
		return ApplyStatus{}, ctx.Err()
	}
	if _, err := (&typst.Installer{Dir: s.eng.DataDir}).Install(ctx); err != nil {
		return ApplyStatus{}, err
	}
	custom, _ := s.store.GetSetting(ctx, model.SettingTypstPath)
	if custom != "" {
		if _, err := typst.Find(custom); err != nil {
			if err := s.store.SetSetting(ctx, model.SettingTypstPath, ""); err != nil {
				return ApplyStatus{}, err
			}
		}
	}
	return s.Status(ctx), nil
}

// SetEntailment turns the optional LLM faithfulness check on or off.
func (s *ApplyService) SetEntailment(ctx context.Context, on bool) error {
	v := "1"
	if !on {
		v = "0"
	}
	return s.store.SetSetting(ctx, apply.SettingEntailment, v)
}

// List returns all application packages, newest first.
func (s *ApplyService) List(ctx context.Context) ([]model.ApplicationSummary, error) {
	return s.store.ListApplications(ctx)
}

// Get returns the package of a job, or null when none exists yet.
func (s *ApplyService) Get(ctx context.Context, jobID int64) (*apply.View, error) {
	return s.eng.Get(ctx, jobID)
}

func (s *ApplyService) progress(jobID int64) apply.Progress {
	return func(stage string, step, total int) {
		if s.Emit != nil {
			s.Emit(ApplyProgress{JobID: jobID, Stage: stage, Step: step, Total: total})
		}
	}
}

// Generate builds (or rebuilds) the whole package. lang is "tr", "en" or ""
// (the posting's language); note is the user's own motivation sentence for
// the letter. This replaces user edits: the UI asks for confirmation first.
func (s *ApplyService) Generate(ctx context.Context, jobID int64, lang, note string) (*apply.View, error) {
	return s.eng.Generate(ctx, jobID, lang, note, s.progress(jobID))
}

// GenerateLocal builds (or rebuilds) the package without a provider: nothing
// leaves this computer and nothing is rewritten.
func (s *ApplyService) GenerateLocal(ctx context.Context, jobID int64, lang, note string) (*apply.View, error) {
	return s.eng.GenerateLocal(ctx, jobID, lang, note)
}

// Regenerate rebuilds one section: "cv", "letter" or "answers".
func (s *ApplyService) Regenerate(ctx context.Context, jobID int64, section, note string) (*apply.View, error) {
	return s.eng.Regenerate(ctx, jobID, section, note, s.progress(jobID))
}

// SaveCV stores the edited bullets (order, removals, additions, text).
func (s *ApplyService) SaveCV(ctx context.Context, jobID int64, edits []apply.BulletEdit) (*apply.View, error) {
	return s.eng.SaveCV(ctx, jobID, edits)
}

// SetItem puts a certificate or a project without bullets on the CV, or takes it off.
func (s *ApplyService) SetItem(ctx context.Context, jobID int64, id string, on bool) (*apply.View, error) {
	return s.eng.SetItem(ctx, jobID, id, on)
}

// SaveLetter stores the cover letter text.
func (s *ApplyService) SaveLetter(ctx context.Context, jobID int64, text string) (*apply.View, error) {
	return s.eng.SaveLetter(ctx, jobID, text)
}

// SaveNote stores the motivation note for the next letter.
func (s *ApplyService) SaveNote(ctx context.Context, jobID int64, note string) (*apply.View, error) {
	return s.eng.SaveNote(ctx, jobID, note)
}

// SaveAnswers stores edited form answers.
func (s *ApplyService) SaveAnswers(ctx context.Context, jobID int64, edits []apply.AnswerEdit) (*apply.View, error) {
	return s.eng.SaveAnswers(ctx, jobID, edits)
}

// SetStatus sets draft, ready or applied ("Başvuruldu" also marks the job).
func (s *ApplyService) SetStatus(ctx context.Context, jobID int64, status string) (*apply.View, error) {
	return s.eng.SetStatus(ctx, jobID, status)
}

// Preview renders PNG pages of the current CV.
func (s *ApplyService) Preview(ctx context.Context, jobID int64) (apply.PreviewResult, error) {
	return s.eng.Preview(ctx, jobID)
}

// CheckATS renders the PDF and reads its text back.
func (s *ApplyService) CheckATS(ctx context.Context, jobID int64) (apply.ATSReport, error) {
	return s.eng.CheckATS(ctx, jobID)
}

// Delete removes the package.
func (s *ApplyService) Delete(ctx context.Context, jobID int64) error {
	return s.eng.Delete(ctx, jobID)
}

// SavePDF asks where to save the CV, writes it there and also refreshes the
// files in the application folder. It returns the chosen path ("" when the
// user cancelled).
func (s *ApplyService) SavePDF(ctx context.Context, jobID int64) (string, error) {
	app := application.Get()
	if app == nil {
		return "", i18n.NewError("svc.theAppIsNotReady")
	}
	pdf, cv, a, err := s.eng.RenderPDF(ctx, jobID)
	if err != nil {
		return "", err
	}
	dest, err := app.Dialog.SaveFile().
		SetMessage(i18n.L("svc.savePDF")).
		SetFilename(apply.PDFFileName(cv.Name, a.Lang)).
		AddFilter("PDF", "*.pdf").
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil || dest == "" {
		return "", err
	}
	if err := os.WriteFile(dest, pdf, 0o644); err != nil {
		return "", err
	}
	_, _, _ = s.eng.WriteFiles(ctx, jobID) // keep the folder copy current; the user's copy is already saved
	return dest, nil
}

// RevealFolder writes the current files into the application folder and
// shows it in Finder / Explorer.
func (s *ApplyService) RevealFolder(ctx context.Context, jobID int64) error {
	folder, pdfPath, err := s.eng.WriteFiles(ctx, jobID)
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", pdfPath).Start()
	case "windows":
		return procutil.SelectInExplorer(filepath.Clean(pdfPath)).Start()
	default:
		return exec.Command("xdg-open", folder).Start()
	}
}
