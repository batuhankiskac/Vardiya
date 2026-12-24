package services

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/quality"
	"github.com/batuhankiskac/vardiya/internal/qualityscan"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// Settings keys and the keychain id of the IMAP password. The password is
// only ever in the OS keychain; the settings rows hold no secret.
const (
	settingIMAPConfig        = "email.imap.config"
	settingIMAPState         = "email.imap.state"
	settingIMAPLast          = "email.imap.last_check"
	settingIMAPResponseState = "email.imap.response_state"
	settingIMAPResponseLast  = "email.imap.response_last_check"
	keyIMAPPassword          = "email-imap-password"
	keyIMAPHost              = "email-imap-password-host" // the server the password was typed for

	maxImportFileBytes = 64 << 20
	maxAddBatch        = 200
	maxResponseRounds  = 30 // fetches in one check for responses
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
	// fetchResponses is emailimport.FetchResponses (whole folder, no sender filter).
	fetchResponses   func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error)
	checking         sync.Mutex
	responseChecking sync.Mutex
}

// NewEmailService binds the service.
func NewEmailService(st *store.Store, p *pipeline.Pipeline, f *webfetch.Fetcher, keys llm.KeyStore) *EmailService {
	return &EmailService{store: st, pipe: p, fetcher: f, keys: keys,
		fetchIMAP: emailimport.FetchNew, fetchResponses: emailimport.FetchResponses}
}

// EmailPreview is what the dialog shows before anything is added.
type EmailPreview struct {
	Messages   int                     `json:"messages"` // e-mails read
	Candidates []emailimport.Candidate `json:"candidates"`
	Skipped    int                     `json:"skipped"` // files that could not be read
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
		return EmailPreview{}, i18n.NewError("svc.theTextIsTooLarge")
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
	unread := 0
	for _, b64 := range filesBase64 {
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			firstErr = i18n.NewError("svc.couldNotReadTheFile")
			unread++
			continue
		}
		msgs, err := emailimport.ParseInput(raw)
		if err != nil {
			firstErr = err
			unread++
			continue
		}
		all = append(all, msgs...)
	}
	if len(all) == 0 {
		if firstErr == nil {
			firstErr = i18n.NewError("svc.noEmailFound")
		}
		return EmailPreview{}, firstErr
	}
	pv, err := s.preview(ctx, all)
	pv.Skipped += unread
	return pv, err
}

// PickFiles opens the system file dialog for .eml/.mbox files and parses them.
func (s *EmailService) PickFiles(ctx context.Context) (EmailPreview, error) {
	app := application.Get()
	if app == nil {
		return EmailPreview{}, i18n.NewError("svc.theAppIsNotReady")
	}
	paths, err := app.Dialog.OpenFile().
		SetTitle(i18n.L("svc.chooseAlertEmails")).
		AddFilter(i18n.L("svc.emailFiles"), "*.eml;*.mbox;*.txt").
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
	unread := 0
	for _, p := range paths {
		raw, err := readLimited(p)
		if err != nil {
			firstErr = err
			unread++
			continue
		}
		msgs, err := emailimport.ParseInput(raw)
		if err != nil {
			firstErr = err
			unread++
			continue
		}
		all = append(all, msgs...)
	}
	if len(all) == 0 {
		return EmailPreview{}, firstErr
	}
	pv, err := s.preview(ctx, all)
	pv.Skipped += unread
	return pv, err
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
		return nil, i18n.NewError("svc.theFileExceedsThe64", path)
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
		return sum, i18n.NewError("svc.tooManyAdded", maxAddBatch)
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

// sameMailbox reports whether cfg is still the saved mailbox. When another one
// was saved during a check, the position reached is not valid for it.
func (s *EmailService) sameMailbox(ctx context.Context, cfg emailimport.IMAPConfig) bool {
	now, _ := s.loadIMAP(ctx)
	return now.Host == cfg.Host && now.Username == cfg.Username && now.Folder == cfg.Folder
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
	if _, err := s.imapPassword(cfg.Host); err == nil {
		out.HasPassword = true
	}
	out.LastCheck, _ = s.store.GetSetting(ctx, settingIMAPLast)
	return out, nil
}

// SaveIMAP validates and stores the configuration. password == "" keeps the
// stored one; clearPassword removes it. Changing server, user, folder or senders
// resets the "last seen" position so the next check starts fresh.
func (s *EmailService) SaveIMAP(ctx context.Context, cfg emailimport.IMAPConfig, password string, clearPassword bool) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	prev, _ := s.loadIMAP(ctx)
	s.bindPassword(prev.Host)
	b, _ := json.Marshal(cfg)
	if err := s.store.SetSetting(ctx, settingIMAPConfig, string(b)); err != nil {
		return err
	}
	// The keychain write spans a trust boundary and comes last; when it
	// fails, roll the config row back so a save the UI was told failed
	// leaves no partial state behind (same class as SaveProvider).
	var kerr error
	switch {
	case clearPassword:
		kerr = s.keys.Delete(keyIMAPPassword)
	case password != "":
		old, _ := s.keys.Get(keyIMAPHost)
		if kerr = s.keys.Set(keyIMAPHost, cfg.Host); kerr == nil {
			if kerr = s.keys.Set(keyIMAPPassword, password); kerr != nil && old != "" {
				_ = s.keys.Set(keyIMAPHost, old)
			}
		}
	}
	if kerr != nil {
		prevB, _ := json.Marshal(prev)
		if rbErr := s.store.SetSetting(ctx, settingIMAPConfig, string(prevB)); rbErr != nil {
			return errors.Join(kerr, rbErr)
		}
		return kerr
	}
	// Last, so a failed save keeps the mailbox position too.
	if prev.Host != cfg.Host || prev.Username != cfg.Username || prev.Folder != cfg.Folder {
		if err := s.store.SetSetting(ctx, settingIMAPState, "{}"); err != nil {
			return err
		}
		if err := s.store.SetSetting(ctx, settingIMAPResponseState, "{}"); err != nil {
			return err
		}
	}
	if !slices.Equal(prev.Senders, cfg.Senders) {
		// Alerts of a new sender may be waiting below the position.
		return s.store.SetSetting(ctx, settingIMAPState, "{}")
	}
	return nil
}

// CheckIMAP fetches new messages (read-only) and returns the candidates for
// the preview. The position advances once the messages were parsed; jobs the
// user does not add now stay reachable through the e-mail itself.
func (s *EmailService) CheckIMAP(ctx context.Context) (EmailPreview, error) {
	if !s.checking.TryLock() {
		return EmailPreview{}, i18n.NewError("svc.aCheckIsAlreadyRunning")
	}
	defer s.checking.Unlock()
	cfg, state := s.loadIMAP(ctx)
	if cfg.Host == "" {
		return EmailPreview{}, i18n.NewError("svc.saveTheImapSettingsFirst")
	}
	pw, err := s.imapPassword(cfg.Host)
	if err != nil {
		return EmailPreview{}, i18n.NewError("svc.noAppPasswordSaved")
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
	pv.Messages, pv.More = len(res.Messages), res.More
	// Alerts of a sender added during the check may wait below the position.
	if now, _ := s.loadIMAP(ctx); !s.sameMailbox(ctx, cfg) || !slices.Equal(now.Senders, cfg.Senders) {
		return pv, nil
	}
	b, _ := json.Marshal(res.State)
	if err := s.store.SetSetting(ctx, settingIMAPState, string(b)); err != nil {
		return pv, err
	}
	_ = s.store.SetSetting(ctx, settingIMAPLast, model.FormatTime(time.Now()))
	return pv, nil
}

// ServiceStartup runs the response scan in the background when IMAP is
// configured with a stored password: once shortly after launch, then hourly.
// Job-alert imports still run only when the user presses "Şimdi kontrol et".
func (s *EmailService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go func() {
		cfg, _ := s.loadIMAP(ctx)
		s.bindPassword(cfg.Host)
		select {
		case <-time.After(20 * time.Second):
		case <-ctx.Done():
			return
		}
		tick := time.NewTicker(CheckInterval)
		defer tick.Stop()
		for {
			s.autoCheckResponses(ctx)
			select {
			case <-tick.C:
			case <-ctx.Done():
				return
			}
		}
	}()
	return nil
}

// imapPassword returns the stored password only for the server it was typed
// for: the host comes from the database, which the user or an imported backup
// can change.
func (s *EmailService) imapPassword(host string) (string, error) {
	switch bound, err := s.keys.Get(keyIMAPHost); {
	case errors.Is(err, llm.ErrNoKey): // saved by an older version
	case err != nil:
		return "", err
	case !strings.EqualFold(bound, host):
		return "", llm.ErrNoKey
	}
	return s.keys.Get(keyIMAPPassword)
}

// bindPassword records the server of a password saved by an older version.
func (s *EmailService) bindPassword(host string) {
	if host == "" {
		return
	}
	if _, err := s.keys.Get(keyIMAPHost); !errors.Is(err, llm.ErrNoKey) {
		return
	}
	if _, err := s.keys.Get(keyIMAPPassword); err == nil {
		_ = s.keys.Set(keyIMAPHost, host)
	}
}

func (s *EmailService) autoCheckResponses(ctx context.Context) {
	cfg, _ := s.loadIMAP(ctx)
	if cfg.Host == "" {
		return
	}
	if _, err := s.imapPassword(cfg.Host); err != nil {
		return
	}
	if _, err := s.CheckResponses(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("email response check", "err", err)
	}
}

func (s *EmailService) loadResponseState(ctx context.Context) emailimport.IMAPState {
	var st emailimport.IMAPState
	if v, err := s.store.GetSetting(ctx, settingIMAPResponseState); err == nil {
		_ = json.Unmarshal([]byte(v), &st)
	}
	return st
}

// CheckResponses scans new mailbox messages for application responses
// (acknowledgements, interview invitations, offers, rejections), matches the
// unambiguous ones to tracked applied/interview jobs and advances their
// state monotonically. Every classified message is recorded in
// email_responses for UI history and dedup, even when unmatched.
func (s *EmailService) CheckResponses(ctx context.Context) (model.EmailResponseSummary, error) {
	var sum model.EmailResponseSummary
	if !s.responseChecking.TryLock() {
		return sum, i18n.NewError("svc.aReplyScanIsAlready")
	}
	defer s.responseChecking.Unlock()
	// One fetch is a small part of a full mailbox, the oldest mails first: go on
	// until the newest are read as well.
	for round := range maxResponseRounds {
		part, err := s.checkResponsesOnce(ctx)
		if err != nil {
			if round == 0 || ctx.Err() != nil {
				return sum, err
			}
			slog.Warn("email response check", "err", err) // what was read is saved
			break
		}
		sum.Scanned += part.Scanned
		sum.Detected += part.Detected
		sum.Updated += part.Updated
		sum.Unmatched += part.Unmatched
		sum.Duplicates += part.Duplicates
		if sum.More = part.More; !sum.More {
			break
		}
	}
	return sum, nil
}

func (s *EmailService) checkResponsesOnce(ctx context.Context) (model.EmailResponseSummary, error) {
	var sum model.EmailResponseSummary
	cfg, _ := s.loadIMAP(ctx)
	if cfg.Host == "" {
		return sum, i18n.NewError("svc.saveTheImapSettingsFirst")
	}
	pw, err := s.imapPassword(cfg.Host)
	if err != nil {
		return sum, i18n.NewError("svc.noAppPasswordSaved")
	}
	state := s.loadResponseState(ctx)
	res, err := s.fetchResponses(ctx, cfg, pw, state)
	if err != nil {
		return sum, err
	}
	sum.More = res.More

	targets, err := s.store.ListResponseTargets(ctx)
	if err != nil {
		return sum, err
	}
	current := make(map[int64]model.UserState, len(targets))
	for _, t := range targets {
		current[t.JobID] = model.UserState(t.State)
	}
	now := time.Now()
	for _, raw := range res.Messages {
		if err := ctx.Err(); err != nil {
			return sum, err
		}
		m, err := emailimport.ParseMessage(raw)
		if err != nil {
			continue
		}
		sum.Scanned++
		if strings.EqualFold(m.From, cfg.Username) && !emailimport.IsForward(m) {
			continue // a folder with all mails also holds what the user wrote
		}
		mid := responseMessageID(m)
		exists, err := s.store.EmailResponseExists(ctx, mid)
		if err != nil {
			return sum, err
		}
		if exists {
			sum.Duplicates++
			continue
		}
		resp, ok := emailimport.ClassifyResponse(m)
		if !ok {
			continue
		}
		sum.Detected++

		target, matched, _ := matchResponseTarget(resp, m, targetsFor(m, targets))
		// The titles of the employer take a scan of all jobs: not for the plain case.
		if n := textnorm.Key(resp.Title); matched && n != "" && n != textnorm.Key(target.Title) && n != textnorm.Key(baseTitle(target.Title)) {
			// The mail may name another job of this employer, one that already has
			// its answer or was never marked as applied.
			others, err := s.store.EmployerJobTitles(ctx, target.Company, target.JobID)
			if err != nil {
				return sum, err
			}
			matched = !namesOther(resp.Title, target.Title, others)
		}
		rec := model.EmailResponse{
			MessageID:  mid,
			Kind:       string(resp.Kind),
			Subject:    cutRunes(strings.TrimSpace(m.Subject), 300),
			FromAddr:   cutRunes(m.From, 200),
			ReceivedAt: m.DateString(),
			Excerpt:    cutRunes(resp.Excerpt, 500),
		}
		if rec.ReceivedAt == "" {
			rec.ReceivedAt = model.FormatTime(now)
		}
		if matched {
			rec.JobID = target.JobID
			from := current[target.JobID]
			if from == "" {
				from = model.UserState(target.State)
			}
			// The user may have changed the state since the list was read.
			if j, err := s.store.GetJob(ctx, target.JobID); err == nil {
				from = j.UserState
			}
			to, changes := nextResponseState(resp.Kind, from)
			rec.FromState, rec.ToState = string(from), string(to)
			if changes {
				if err := s.store.SetUserState(ctx, target.JobID, to); err != nil {
					return sum, err
				}
				current[target.JobID] = to
				// Update the in-memory target so later messages in the same
				// batch see the new state.
				for i := range targets {
					if targets[i].JobID == target.JobID {
						targets[i].State = string(to)
					}
				}
			}
			inserted, err := s.store.RecordEmailResponse(ctx, rec)
			if err != nil {
				return sum, err
			}
			if !inserted {
				sum.Duplicates++
				continue
			}
			if changes {
				sum.Updated++
			}
		} else {
			sum.Unmatched++
			inserted, err := s.store.RecordEmailResponse(ctx, rec)
			if err != nil {
				return sum, err
			}
			if !inserted {
				sum.Duplicates++
			}
		}
	}

	if !s.sameMailbox(ctx, cfg) {
		return sum, nil
	}
	b, _ := json.Marshal(res.State)
	if err := s.store.SetSetting(ctx, settingIMAPResponseState, string(b)); err != nil {
		return sum, err
	}
	_ = s.store.SetSetting(ctx, settingIMAPResponseLast, model.FormatTime(now))
	return sum, nil
}

// ResponseLog returns recent detected response e-mails for the tracker panel.
func (s *EmailService) ResponseLog(ctx context.Context, limit int) ([]model.EmailResponse, error) {
	return s.store.ListEmailResponses(ctx, limit)
}

func responseMessageID(m emailimport.Message) string {
	if id := strings.Trim(strings.TrimSpace(m.MessageID), "<>"); strings.TrimSpace(id) != "" {
		return cutRunes(strings.TrimSpace(id), 512)
	}
	h := sha256.New()
	h.Write([]byte(m.From))
	h.Write([]byte{0})
	h.Write([]byte(m.Subject))
	h.Write([]byte{0})
	h.Write([]byte(m.Date.UTC().Format(time.RFC3339)))
	h.Write([]byte{0})
	h.Write([]byte(m.Text))
	h.Write([]byte{0})
	h.Write([]byte(m.HTML))
	return fmt.Sprintf("derived:%x", h.Sum(nil)[:12])
}

func cutRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n])
	}
	return string(r)
}

// nextResponseState applies only monotonic tracker transitions:
// applied→interview, applied|interview→offer, applied|interview→rejected.
// Acknowledgements never change state; offer/rejected and new/saved/preparing/
// hidden are never downgraded or touched.
func nextResponseState(kind emailimport.ResponseKind, current model.UserState) (model.UserState, bool) {
	switch kind {
	case emailimport.ResponseInterview:
		if current == model.StateApplied {
			return model.StateInterview, true
		}
	case emailimport.ResponseOffer:
		if current == model.StateApplied || current == model.StateInterview {
			return model.StateOffer, true
		}
	case emailimport.ResponseRejected:
		if current == model.StateApplied || current == model.StateInterview {
			return model.StateRejected, true
		}
	}
	return current, false
}

var jobBoardHosts = emailimport.JobBoardDomains

// sharedATSHosts serve every customer from a subdomain, so the registrable domain
// says nothing about the company; only the exact host does.
var sharedATSHosts = emailimport.SharedATSHosts

func hostUnder(host string, domains map[string]bool) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for d := range domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func hostOf(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
}

// multiLabelSuffixes are common public suffixes made of two labels: the
// registrable domain of acme.com.tr is acme.com.tr, not com.tr.
var multiLabelSuffixes = map[string]bool{
	"com.tr": true, "org.tr": true, "net.tr": true, "gov.tr": true, "edu.tr": true,
	"gen.tr": true, "biz.tr": true, "info.tr": true, "av.tr": true, "dr.tr": true,
	"bel.tr": true, "pol.tr": true, "k12.tr": true,
	"co.uk": true, "org.uk": true, "me.uk": true, "ltd.uk": true, "plc.uk": true,
	"net.uk": true, "ac.uk": true, "gov.uk": true, "edu.uk": true,
	"com.au": true, "net.au": true, "org.au": true, "edu.au": true, "gov.au": true,
	"asn.au": true, "id.au": true,
	"co.nz": true, "net.nz": true, "org.nz": true, "govt.nz": true, "ac.nz": true,
	"com.de": true, "com.br": true, "net.br": true, "org.br": true,
	"co.jp": true, "ne.jp": true, "or.jp": true, "ac.jp": true, "go.jp": true,
	"co.in": true, "net.in": true, "org.in": true, "gov.in": true, "ac.in": true,
	"co.za": true, "org.za": true, "com.mx": true, "com.sg": true, "com.hk": true,
	"com.tw": true, "com.cn": true, "net.cn": true, "org.cn": true, "com.ar": true,
	"com.ua": true, "com.ru": true, "co.kr": true, "or.kr": true, "ac.kr": true,
}

func registrable(host string) string {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	parts := strings.Split(host, ".")
	if len(parts) < 2 {
		return host
	}
	take := 2
	if len(parts) >= 3 && multiLabelSuffixes[parts[len(parts)-2]+"."+parts[len(parts)-1]] {
		take = 3
	}
	if len(parts) < take {
		return host
	}
	return strings.Join(parts[len(parts)-take:], ".")
}

func compactKey(s string) string {
	return strings.ReplaceAll(textnorm.Key(s), " ", "")
}

// targetsFor leaves out jobs applied to after m was sent: an old rejection does
// not answer a new application. A day of slack covers late marking.
func targetsFor(m emailimport.Message, targets []model.ResponseTarget) []model.ResponseTarget {
	if m.Date.IsZero() {
		return targets
	}
	out := make([]model.ResponseTarget, 0, len(targets))
	for _, t := range targets {
		if at := model.ParseTime(t.AppliedAt); at.IsZero() || !m.Date.Before(at.Add(-24*time.Hour)) {
			out = append(out, t)
		}
	}
	return out
}

// matchResponseTarget finds the job a response is about. It requires a
// normalized company match (name, slug or web/email domain), never a fuzzy one,
// and returns ambiguous=true when more than one job fits. The jobs that already
// have their answer take part, so a mail about one of them does not move
// another; one is returned only when the mail names its title.
func matchResponseTarget(resp emailimport.Response, m emailimport.Message, targets []model.ResponseTarget) (model.ResponseTarget, bool, bool) {
	hints := append([]string(nil), resp.CompanyHints...)
	if resp.Company != "" {
		hints = append(hints, resp.Company)
	}
	senderHost := hostOf(m.FromDomain())
	senderBase := registrable(senderHost)
	label, _, _ := strings.Cut(senderBase, ".")
	if senderHost == "" || hostUnder(senderHost, jobBoardHosts) {
		// "Kariyer.net" as the sender is the platform, not the employer.
		hints = slices.DeleteFunc(hints, func(h string) bool {
			k := compactKey(h)
			return k != "" && (k == compactKey(label) || k == compactKey(senderBase))
		})
		senderHost, senderBase, label = "", "", ""
	}
	if label != "" && hasWords(m.FromName+" "+resp.Text, label) {
		label = "" // the mail itself says the name too
	}

	matched := companyTargets(hints, label, senderHost, senderBase, targets, false)
	if len(matched) == 0 {
		matched = companyTargets(resp.Mentioned, "", "", "", targets, true)
	}
	// Together: "Nurse - Leeds" at the longer name goes before "Nurse" at the shorter.
	named := titledTargets(resp, append(slices.Clone(matched), longerNames(hints, matched, targets)...))
	if here := slices.DeleteFunc(slices.Clone(named), func(t model.ResponseTarget) bool { return !slices.Contains(matched, t) }); len(here) > 0 {
		named = here
	}
	if len(named) == 1 {
		return named[0], true, false // open or not: the log shows the job
	}
	if len(named) > 1 {
		// The mail fits more than one title (a base form such as "Cook" fits
		// "Cook (York)" and "Cook (Leeds)"). Only a word-for-word title in
		// the mail picks a clear winner; which of them is still open does
		// not resolve the ambiguity — the mail may answer the closed one.
		if title := textnorm.Key(strings.TrimSpace(resp.Title)); title != "" {
			var exact []model.ResponseTarget
			for _, t := range named {
				if textnorm.Key(t.Title) == title {
					exact = append(exact, t)
				}
			}
			if len(exact) == 1 {
				return exact[0], true, false
			}
		}
		return model.ResponseTarget{}, false, true
	}
	matched = slices.DeleteFunc(matched, func(t model.ResponseTarget) bool { return !openTarget(t) })
	if len(matched) == 0 {
		return model.ResponseTarget{}, false, false
	}
	if len(matched) > 1 && strings.TrimSpace(resp.Title) != "" {
		var narrowed []model.ResponseTarget
		for _, t := range matched {
			if titleFits(resp.Title, t.Title) {
				narrowed = append(narrowed, t)
			}
		}
		if len(narrowed) == 1 {
			return narrowed[0], true, false
		}
	}
	if len(matched) > 1 {
		return model.ResponseTarget{}, false, true
	}
	if otherWork(resp, matched[0]) {
		return model.ResponseTarget{}, false, false
	}
	if namesUnrelatedTitle(resp, matched[0]) {
		return model.ResponseTarget{}, false, false
	}
	return matched[0], true, false
}

// namesUnrelatedTitle reports whether the mail names a position that is plainly
// not the target's: the named title neither fits the target's title (also in
// its base form) nor shares a meaningful word with it, and both are written in
// the same language, so this is not a translated name either. The mail answers
// an application that is not in the list (EM-142); assigning it here would move
// another application of the same employer, often in the same field of work.
// Different languages keep the old behaviour: the mail may name the same job in
// the other language, which the word overlap cannot see.
func namesUnrelatedTitle(resp emailimport.Response, t model.ResponseTarget) bool {
	named := strings.TrimSpace(resp.Title)
	if named == "" {
		return false
	}
	// A generic wording ("the full time role") is no evidence about which
	// position the mail means; the rule needs a word that names a job.
	meaningful := false
	for _, w := range strings.Fields(textnorm.Key(named)) {
		if len([]rune(w)) >= 3 && !titleStopWords[w] {
			meaningful = true
			break
		}
	}
	if !meaningful {
		return false
	}
	if titleFits(named, t.Title) || titleFits(named, baseTitle(t.Title)) {
		return false
	}
	if meaningfulOverlap(named, t.Title) {
		return false
	}
	return likelyTurkish(named) == likelyTurkish(t.Title)
}

// titleStopWords are words that say a level or a generic kind of position, not
// which position it is: their overlap does not make two titles the same job.
var titleStopWords = map[string]bool{
	"senior": true, "junior": true, "lead": true, "head": true, "chief": true,
	"kidemli": true, "bas": true,
	"manager": true, "mudur": true, "muduru": true, "sorumlu": true, "sorumlusu": true,
	"sef": true, "sefi": true,
	"uzman": true, "uzmani": true, "specialist": true, "consultant": true, "danisman": true, "danismani": true,
	"asistan": true, "asistani": true, "assistant": true,
	"eleman": true, "elemani": true, "clerk": true, "officer": true,
	"koordinator": true, "coordinator": true,
	"temsilci": true, "temsilcisi": true, "representative": true, "advisor": true,
	"personel": true, "personeli": true, "staff": true,
	"intern": true, "stajyer": true, "trainee": true, "associate": true,
	"full": true, "part": true, "time": true, "tam": true, "yari": true, "zamanli": true,
	"uzaktan": true, "remote": true, "hybrid": true, "hibrit": true,
	"ve": true, "of": true, "the": true, "and": true, "for": true, "de": true, "da": true,
	"role": true, "position": true, "job": true, "opening": true, "internship": true,
	"pozisyon": true, "pozisyonu": true, "ilan": true, "ilani": true, "rol": true, "rolu": true,
}

// meaningfulOverlap reports whether two titles share a word that says which
// position it is, not just a level or a generic kind ("Hemşire" in "Klinik
// Hemşiresi" and "Hemşire"; not "Uzmanı" in every second Turkish title).
func meaningfulOverlap(a, b string) bool {
	wb := strings.Fields(textnorm.Key(b))
	for _, w := range strings.Fields(textnorm.Key(a)) {
		if len([]rune(w)) < 3 || titleStopWords[w] {
			continue
		}
		if slices.Contains(wb, w) {
			return true
		}
	}
	return false
}

// turkishTitleWords are words that mark a title as Turkish; the check runs on
// whole words after folding, so "asistan" does not mark the English
// "assistant".
var turkishTitleWords = map[string]bool{
	"hemsire": true, "hemsiresi": true, "asci": true, "ascibasi": true, "garson": true,
	"kasiyer": true, "sofor": true, "kaynakci": true, "elektrikci": true,
	"teknisyen": true, "teknisyeni": true, "ogretmen": true, "ogretmeni": true,
	"muhasebe": true, "finans": true, "satis": true, "musteri": true,
	"depo": true, "lojistik": true, "sehir": true,
	"danismani": true, "danisman": true, "uzmani": true, "uzman": true,
	"muduru": true, "mudur": true, "elemani": true, "eleman": true,
	"analisti": true, "analist": true, "asistani": true, "asistan": true,
	"sorumlusu": true, "sorumlu": true, "yardimcisi": true, "yardimci": true,
	"muhendisi": true, "muhendis": true, "gelistirici": true,
	"bakicisi": true, "bakici": true, "sefi": true,
	"isi": true, "pozisyonu": true, "ilani": true,
}

// likelyTurkish reports whether a title looks Turkish rather than English,
// by its letters or its whole words. It decides only whether a named title
// may be the same job written in the other language.
func likelyTurkish(s string) bool {
	for _, r := range s {
		if strings.ContainsRune("çğıİöşüÇĞİÖŞÜ", r) {
			return true
		}
	}
	for _, w := range strings.Fields(textnorm.Fold(s)) {
		if turkishTitleWords[w] {
			return true
		}
	}
	return false
}

// titledTargets returns the targets whose title stands in the mail.
func titledTargets(resp emailimport.Response, targets []model.ResponseTarget) []model.ResponseTarget {
	titles := make([]string, len(targets))
	for i, t := range targets {
		titles[i] = t.Title
	}
	names := calledIn(resp.Text, resp.Title, titles)
	in := titlesIn(resp.Text, names, true)
	var out []model.ResponseTarget
	for i, t := range targets {
		if in[textnorm.Key(names[i])] {
			out = append(out, t)
		}
	}
	return out
}

// longerNames returns the targets at an employer whose name goes on after the one
// the mail gives: jobs at "Acme" matched, but the one it names may be found at
// "Acme Teknoloji". A mail of "Acme Foods" names neither.
func longerNames(hints []string, matched, targets []model.ResponseTarget) []model.ResponseTarget {
	if len(matched) == 0 {
		return nil
	}
	name := quality.CompanyName(matched[0].Company)
	if len([]rune(name)) < 3 || slices.ContainsFunc(matched, func(t model.ResponseTarget) bool {
		return quality.CompanyName(t.Company) != name
	}) || slices.ContainsFunc(hints, func(h string) bool {
		h, _, _ = strings.Cut(h, ". ") // it may run into the next sentence
		return strings.HasPrefix(quality.CompanyName(h), name+" ")
	}) {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(targets), func(t model.ResponseTarget) bool {
		return !strings.HasPrefix(quality.CompanyName(t.Company), name+" ")
	})
}

// openTarget: only a job in applied or interview can be advanced.
func openTarget(t model.ResponseTarget) bool {
	return t.State == string(model.StateApplied) || t.State == string(model.StateInterview)
}

var (
	reWord = regexp.MustCompile(`[\pL\pN\pM]+`)
	// reInSentence: a title inside a sentence has a common word next to it ("the
	// Nurse position", "applied for Nurse") or a label ("Position: Nurse").
	reInSentenceTo   = regexp.MustCompile(`(?:\p{Ll}[ \t\x{a0}]+|:[ \t\x{a0}]*)["'“‘(*]*$`)
	reTitleExtra     = regexp.MustCompile(`\s*[(\[|,]|\s[-–—]\s`)
	reNextSentence   = regexp.MustCompile(`\.\s+\p{Lu}`)
	reInSentenceFrom = regexp.MustCompile(`^["'”’)*]*\s+\p{Ll}[\p{Ll}'’]*(?:[.,]?\s|$)`)
)

// titlesIn returns the keys of the titles that stand in the text. "Nurse Manager"
// does not name the job "Nurse". inSentence: the text is a mail, whose first line
// is the subject, and "HR Manager" below a name is the writer's own title.
func titlesIn(text string, titles []string, inSentence bool) map[string]bool {
	var keys []string
	for _, t := range titles {
		if k := textnorm.Key(t); k != "" {
			keys = append(keys, k)
		}
	}
	slices.SortStableFunc(keys, func(a, b string) int { return len(b) - len(a) })
	locs := reWord.FindAllStringIndex(text, -1)
	words := make([]string, len(locs))
	for i, l := range locs {
		words[i] = textnorm.Key(text[l[0]:l[1]])
	}
	subject := strings.IndexByte(text, '\n')
	in := map[string]bool{}
	for _, k := range keys {
		w := strings.Fields(k)
		for i := 0; i+len(w) <= len(words); i++ {
			if !slices.Equal(words[i:i+len(w)], w) {
				continue
			}
			from, to := locs[i][0], locs[i+len(w)-1][1]
			if !inSentence || from < subject || reInSentenceTo.MatchString(text[max(0, from-20):from]) || reInSentenceFrom.MatchString(text[to:]) {
				in[k] = true
			}
			clear(words[i : i+len(w)]) // the words of one title are not another one
		}
	}
	return in
}

// calledIn returns the titles as the mail would write them: "Senior Nurse" for
// "Senior Nurse (Leeds)", which is not in the text but is named without its end.
// Else only the job "Nurse" would be found in "the Senior Nurse position".
func calledIn(text, named string, titles []string) []string {
	out := slices.Clone(titles)
	// Named with every word but such an end: then "Nurse" is not "Nurse Manager".
	whole := slices.ContainsFunc(titles, func(t string) bool { return textnorm.Key(baseTitle(t)) == textnorm.Key(named) })
	for i, t := range titles {
		if hasWords(text, t) {
			continue
		}
		short := baseTitle(t)
		if short == t || !hasWords(named, short) {
			if short = named; whole || !strings.HasPrefix(textnorm.Key(t), textnorm.Key(named)+" ") {
				continue
			}
		}
		// "Nurse - Leeds" in the mail is not "Nurse - York".
		if textnorm.Key(short) != "" && !slices.ContainsFunc(titles, func(o string) bool { return hasWords(o, short) && hasWords(text, o) }) {
			out[i] = short
		}
	}
	return out
}

// baseTitle cuts the place, contract or code at the end of a title. "Acme - Nurse"
// begins with something else and stays.
func baseTitle(title string) string {
	if loc := reTitleExtra.FindStringIndex(title); loc != nil && loc[0] > 0 && roles.FromTitle(title[:loc[0]], "") == roles.FromTitle(title, "") {
		return title[:loc[0]]
	}
	return title
}

// namesOther reports whether the title a mail names is that of another job of
// the employer, not of the target.
func namesOther(named, target string, others []string) bool {
	// "Nurse" may well be the target "Nurse (Leeds)".
	base := textnorm.Key(baseTitle(target))
	others = slices.DeleteFunc(slices.Clone(others), func(o string) bool { return textnorm.Key(o) == base })
	target = calledIn(named, named, append([]string{target}, others...))[0]
	for i, o := range others {
		if b := baseTitle(o); hasWords(named, b) {
			others[i] = b
		}
	}
	if in := titlesIn(named, append([]string{target}, others...), false); len(in) > 0 {
		return !in[textnorm.Key(target)]
	}
	return !hasWords(target, named) && !titleFits(named, target) &&
		slices.ContainsFunc(others, func(t string) bool { return titleFits(named, t) })
}

// otherWork reports whether the title a mail names is plainly another job than
// t: no word in common and another field of work ("Nurse", "Cook"). The mail is
// about an application that was never entered. "Cook" and "Aşçı" are one field.
func otherWork(resp emailimport.Response, t model.ResponseTarget) bool {
	if reNextSentence.MatchString(resp.Title) {
		return false // it ran into the next sentence
	}
	n := textnorm.Key(resp.Title)
	names := append([]string{t.Company}, resp.CompanyHints...)
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	for _, c := range names {
		if _, after, ok := strings.Cut(" "+n+" ", " "+textnorm.Key(c)+" "); ok && textnorm.Key(c) != "" {
			n = strings.TrimSpace(after) // "Globex firmasına Hemşire pozisyonu için"
		}
	}
	words := strings.Fields(textnorm.Key(t.Title))
	if n == "" || slices.ContainsFunc(strings.Fields(n), func(w string) bool { return slices.Contains(words, w) }) {
		return false
	}
	a, b := roles.FromTitle(n, ""), roles.FromTitle(t.Title, "")
	return a != b && a != roles.Other && b != roles.Other && !(sells(a, n) && sells(b, t.Title))
}

// sells: a "Satış Danışmanı" (retail) or "Müşteri Temsilcisi" (customer service)
// is a "Sales Advisor" in the English mail of the same shop.
func sells(role, title string) bool {
	return role == roles.SalesMarket || role == roles.CustomerSvc || strings.Contains(textnorm.Fold(title), "satis")
}

// titleFits reports whether the title a mail names is the title of a job, or one
// begins with the other.
func titleFits(named, title string) bool {
	tk, jk := textnorm.Key(named), textnorm.Key(title)
	return tk != "" && jk != "" && (jk == tk || strings.HasPrefix(jk, tk+" ") || strings.HasPrefix(tk, jk+" "))
}

func hasWords(title, named string) bool {
	return strings.Contains(" "+textnorm.Key(title)+" ", " "+textnorm.Key(named)+" ")
}

// companyTargets returns the jobs whose company one of the names or the sender's
// domain gives, the best matches only: a mail of "Acme Foods" is about the job
// there, not about the one at "Acme". label is a name known from the sender's
// address alone, which may be that of the parent company. whole: a name must hold
// the whole company name, "Leeds" is not "Leeds City Council".
func companyTargets(names []string, label, senderHost, senderBase string, targets []model.ResponseTarget, whole bool) []model.ResponseTarget {
	var hintKeys []string
	for _, h := range names {
		if k := textnorm.Key(h); len([]rune(k)) >= 2 && !slices.Contains(hintKeys, k) {
			hintKeys = append(hintKeys, k)
		}
	}
	hintNames := make([]string, len(hintKeys)) // "Acme A.Ş." and "Acme" are one employer
	for i, k := range hintKeys {
		hintNames[i] = quality.CompanyName(k)
	}
	var matched []model.ResponseTarget
	best := 0
	seenJob := map[int64]bool{}
	for _, t := range targets {
		if seenJob[t.JobID] {
			continue
		}
		companyKey := quality.CompanyName(t.Company)
		slugKey := textnorm.Key(t.CompanySlug)
		slugCompact := compactKey(t.CompanySlug)
		companyCompact := compactKey(t.Company)
		// Twice the number of words in common, one more for the whole name.
		score := 0
		for i, hk := range hintKeys {
			hCompact, n := strings.ReplaceAll(hk, " ", ""), 0
			hk := hintNames[i]
			switch {
			case hk == companyKey || hintKeys[i] == slugKey,
				hCompact != "" && (hCompact == slugCompact || hCompact == companyCompact):
				n = 2*len(strings.Fields(companyKey)) + 1
			case len([]rune(hk)) >= 3 && companyKey != "" &&
				(!whole && strings.HasPrefix(companyKey, hk+" ") || strings.HasPrefix(hk, companyKey+" ")):
				// Word-boundary shorter name ("acme" vs "acme teknoloji"); not
				// a substring/Levenshtein match.
				n = 2 * min(len(strings.Fields(hk)), len(strings.Fields(companyKey)))
			}
			if n > 0 && label != "" && hCompact == compactKey(label) {
				n = 1
			}
			score = max(score, n)
		}
		if score == 0 && senderBase != "" {
			for _, raw := range []string{t.Website, t.URL} {
				h := hostOf(raw)
				if h == "" || hostUnder(h, jobBoardHosts) {
					continue
				}
				if senderHost == h || senderBase == registrable(h) && !hostUnder(h, sharedATSHosts) {
					score = 1
					break
				}
			}
		}
		if score == 0 || score < best {
			continue
		}
		if score > best {
			matched, best = nil, score
		}
		seenJob[t.JobID] = true
		matched = append(matched, t)
	}
	return matched
}
