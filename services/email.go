package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/qualityscan"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// Settings keys and the keychain id of the IMAP password. The password is
// only ever in the OS keychain; the settings rows hold no secret.
const (
	settingIMAPConfig = "email.imap.config"
	settingIMAPState  = "email.imap.state"
	settingIMAPLast   = "email.imap.last_check"
	keyIMAPPassword   = "email-imap-password"

	maxImportFileBytes = 64 << 20
	maxAddBatch        = 200
)

// EmailService serves "E-posta ile ekle": parsing alert e-mails (files,
// paste, optional read-only IMAP) into a preview, and adding the jobs the
// user picks.
type EmailService struct {
	store   *store.Store
	pipe    *pipeline.Pipeline
	fetcher *webfetch.Fetcher
	keys    llm.KeyStore

	// fetchIMAP is emailimport.FetchNew; tests replace it.
	fetchIMAP func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error)
	checking  sync.Mutex
}

// NewEmailService binds the service.
func NewEmailService(st *store.Store, p *pipeline.Pipeline, f *webfetch.Fetcher, keys llm.KeyStore) *EmailService {
	return &EmailService{store: st, pipe: p, fetcher: f, keys: keys, fetchIMAP: emailimport.FetchNew}
}

// EmailPreview is what the dialog shows before anything is added.
type EmailPreview struct {
	Messages   int                     `json:"messages"` // e-mails read
	Candidates []emailimport.Candidate `json:"candidates"`
	Skipped    int                     `json:"skipped"` // e-mails over the size limit (IMAP)
	More       bool                    `json:"more"`    // IMAP: more new e-mails wait, check again
	Cancelled  bool                    `json:"cancelled"`
}

func (s *EmailService) preview(ctx context.Context, msgs []emailimport.Message) (EmailPreview, error) {
	cands := emailimport.Extract(msgs)
	for i := range cands {
		_, found, err := s.store.JobIDBySource(ctx, cands[i].Source, cands[i].URL)
		if err != nil {
			return EmailPreview{}, err
		}
		cands[i].Exists = found
	}
	if cands == nil {
		cands = []emailimport.Candidate{}
	}
	return EmailPreview{Messages: len(msgs), Candidates: cands}, nil
}

// ParseText reads pasted e-mail source or body text.
func (s *EmailService) ParseText(ctx context.Context, text string) (EmailPreview, error) {
	if len(text) > maxImportFileBytes {
		return EmailPreview{}, errors.New("metin çok büyük")
	}
	msgs, err := emailimport.ParseInput([]byte(text))
	if err != nil {
		return EmailPreview{}, err
	}
	return s.preview(ctx, msgs)
}

// ParseFiles reads dropped .eml/.mbox files given as base64 (the webview
// hands over file contents, not paths).
func (s *EmailService) ParseFiles(ctx context.Context, filesBase64 []string) (EmailPreview, error) {
	var all []emailimport.Message
	var firstErr error
	for _, b64 := range filesBase64 {
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			firstErr = errors.New("dosya okunamadı")
			continue
		}
		msgs, err := emailimport.ParseInput(raw)
		if err != nil {
			firstErr = err
			continue
		}
		all = append(all, msgs...)
	}
	if len(all) == 0 {
		if firstErr == nil {
			firstErr = errors.New("e-posta bulunamadı")
		}
		return EmailPreview{}, firstErr
	}
	return s.preview(ctx, all)
}

// PickFiles opens the system file dialog for .eml/.mbox files and parses them.
func (s *EmailService) PickFiles(ctx context.Context) (EmailPreview, error) {
	app := application.Get()
	if app == nil {
		return EmailPreview{}, errors.New("uygulama hazır değil")
	}
	paths, err := app.Dialog.OpenFile().
		SetTitle("İş alarmı e-postalarını seç").
		AddFilter("E-posta dosyaları", "*.eml;*.mbox;*.txt").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		PromptForMultipleSelection()
	if err != nil {
		return EmailPreview{}, err
	}
	if len(paths) == 0 {
		return EmailPreview{Cancelled: true, Candidates: []emailimport.Candidate{}}, nil
	}
	var all []emailimport.Message
	var firstErr error
	for _, p := range paths {
		raw, err := readLimited(p)
		if err != nil {
			firstErr = err
			continue
		}
		msgs, err := emailimport.ParseInput(raw)
		if err != nil {
			firstErr = err
			continue
		}
		all = append(all, msgs...)
	}
	if len(all) == 0 {
		return EmailPreview{}, firstErr
	}
	return s.preview(ctx, all)
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxImportFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxImportFileBytes {
		return nil, fmt.Errorf("%s: dosya 64 MB sınırını aşıyor", path)
	}
	return b, nil
}

// EmailAddItem is the per-job outcome of AddCandidates.
type EmailAddItem struct {
	Key     string `json:"key"`
	JobID   int64  `json:"jobId"`
	Created bool   `json:"created"`
	Fetched bool   `json:"fetched"`
	Error   string `json:"error"`
	Warning string `json:"warning"`
}

// EmailAddSummary is the result of AddCandidates.
type EmailAddSummary struct {
	Items    []EmailAddItem `json:"items"`
	Created  int            `json:"created"`
	Existing int            `json:"existing"`
	Failed   int            `json:"failed"`
}

// AddCandidates adds the jobs the user ticked in the preview.
func (s *EmailService) AddCandidates(ctx context.Context, items []emailimport.Candidate) (EmailAddSummary, error) {
	sum := EmailAddSummary{Items: []EmailAddItem{}}
	if len(items) > maxAddBatch {
		return sum, fmt.Errorf("tek seferde en fazla %d ilan eklenebilir", maxAddBatch)
	}
	for _, c := range items {
		if err := ctx.Err(); err != nil {
			return sum, err
		}
		c = sanitizeCandidate(c)
		r, err := s.pipe.AddEmailJob(ctx, s.fetcher, c)
		it := EmailAddItem{Key: c.Key, JobID: r.JobID, Created: r.Created, Fetched: r.Fetched, Warning: r.Warning}
		switch {
		case err != nil:
			it.Error = err.Error()
			sum.Failed++
		case r.Created:
			sum.Created++
		default:
			sum.Existing++
		}
		sum.Items = append(sum.Items, it)
	}
	if sum.Created > 0 {
		if _, err := qualityscan.Run(ctx, s.store, time.Now()); err != nil {
			return sum, nil // the jobs are added; flags refresh at the next scan
		}
	}
	return sum, nil
}

// sanitizeCandidate bounds what the UI may send: the link is re-classified
// by the pipeline, the rest is display text.
func sanitizeCandidate(c emailimport.Candidate) emailimport.Candidate {
	cut := func(s string, n int) string {
		s = strings.TrimSpace(s)
		if r := []rune(s); len(r) > n {
			return string(r[:n])
		}
		return s
	}
	c.URL = cut(c.URL, 2048)
	c.Title, c.Company, c.Location = cut(c.Title, 200), cut(c.Company, 200), cut(c.Location, 200)
	c.Snippet, c.Subject, c.From = cut(c.Snippet, 2000), cut(c.Subject, 300), cut(c.From, 200)
	if model.ParseTime(c.PostedAt).IsZero() {
		c.PostedAt = ""
	}
	return c
}

// IMAPSettings is the saved IMAP configuration as the UI sees it. The
// password is never returned, only whether one is stored.
type IMAPSettings struct {
	Config      emailimport.IMAPConfig `json:"config"`
	HasPassword bool                   `json:"hasPassword"`
	LastCheck   string                 `json:"lastCheck"`
	Configured  bool                   `json:"configured"`
}

func (s *EmailService) loadIMAP(ctx context.Context) (cfg emailimport.IMAPConfig, st emailimport.IMAPState) {
	if v, err := s.store.GetSetting(ctx, settingIMAPConfig); err == nil {
		_ = json.Unmarshal([]byte(v), &cfg)
	}
	if v, err := s.store.GetSetting(ctx, settingIMAPState); err == nil {
		_ = json.Unmarshal([]byte(v), &st)
	}
	return cfg, st
}

// GetIMAP returns the saved IMAP configuration.
func (s *EmailService) GetIMAP(ctx context.Context) (IMAPSettings, error) {
	cfg, _ := s.loadIMAP(ctx)
	if cfg.Senders == nil {
		cfg.Senders = []string{}
	}
	out := IMAPSettings{Config: cfg, Configured: cfg.Host != ""}
	if cfg.Folder == "" {
		out.Config.Folder = "INBOX"
	}
	if cfg.Security == "" {
		out.Config.Security = emailimport.SecurityTLS
	}
	if cfg.Port == 0 {
		out.Config.Port = 993
	}
	if _, err := s.keys.Get(keyIMAPPassword); err == nil {
		out.HasPassword = true
	}
	out.LastCheck, _ = s.store.GetSetting(ctx, settingIMAPLast)
	return out, nil
}

// SaveIMAP validates and stores the configuration. password == "" keeps the
// stored one; clearPassword removes it. Changing server, user or folder
// resets the "last seen" position so the next check starts fresh.
func (s *EmailService) SaveIMAP(ctx context.Context, cfg emailimport.IMAPConfig, password string, clearPassword bool) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	prev, _ := s.loadIMAP(ctx)
	if prev.Host != cfg.Host || prev.Username != cfg.Username || prev.Folder != cfg.Folder {
		if err := s.store.SetSetting(ctx, settingIMAPState, "{}"); err != nil {
			return err
		}
	}
	b, _ := json.Marshal(cfg)
	if err := s.store.SetSetting(ctx, settingIMAPConfig, string(b)); err != nil {
		return err
	}
	switch {
	case clearPassword:
		return s.keys.Delete(keyIMAPPassword)
	case password != "":
		return s.keys.Set(keyIMAPPassword, password)
	}
	return nil
}

// CheckIMAP fetches new messages (read-only) and returns the candidates for
// the preview. The position advances once the messages were parsed; jobs the
// user does not add now stay reachable through the e-mail itself.
func (s *EmailService) CheckIMAP(ctx context.Context) (EmailPreview, error) {
	if !s.checking.TryLock() {
		return EmailPreview{}, errors.New("bir kontrol zaten çalışıyor")
	}
	defer s.checking.Unlock()
	cfg, state := s.loadIMAP(ctx)
	if cfg.Host == "" {
		return EmailPreview{}, errors.New("önce IMAP ayarlarını kaydet")
	}
	pw, err := s.keys.Get(keyIMAPPassword)
	if err != nil {
		return EmailPreview{}, errors.New("uygulama şifresi kayıtlı değil")
	}
	res, err := s.fetchIMAP(ctx, cfg, pw, state)
	if err != nil {
		return EmailPreview{}, err
	}
	var msgs []emailimport.Message
	for _, raw := range res.Messages {
		if m, err := emailimport.ParseMessage(raw); err == nil {
			msgs = append(msgs, m)
		}
	}
	pv, err := s.preview(ctx, msgs)
	if err != nil {
		return pv, err
	}
	pv.Messages, pv.Skipped, pv.More = len(res.Messages), res.Skipped, res.More
	b, _ := json.Marshal(res.State)
	if err := s.store.SetSetting(ctx, settingIMAPState, string(b)); err != nil {
		return pv, err
	}
	_ = s.store.SetSetting(ctx, settingIMAPLast, model.FormatTime(time.Now()))
	return pv, nil
}
