package services

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/clip"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// EventJobClipped is emitted with the result when the browser extension added
// a posting.
const EventJobClipped = "jobs:clipped"

const (
	settingClipEnabled = "clip.enabled"
	keyClipToken       = "browser-extension-token" // keychain id
)

// ClipService lets the browser extension send the open posting to the app. It
// is off until the user switches it on.
type ClipService struct {
	store *store.Store
	pipe  *pipeline.Pipeline
	keys  llm.KeyStore
	port  int

	// Emit publishes an added job to the frontend (nil = off).
	Emit func(pipeline.AddResult)

	mu  sync.Mutex
	srv *clip.Server
	err error // why it does not listen although it is on
	// retry is set while another program has the port: it may end.
	retry *time.Timer
}

// clipRetry is how long to wait for a port another program has.
const clipRetry = time.Minute

// NewClipService binds the service.
func NewClipService(st *store.Store, p *pipeline.Pipeline, keys llm.KeyStore) *ClipService {
	return &ClipService{store: st, pipe: p, keys: keys, port: clip.Port}
}

// ServiceStartup starts listening when the user has switched it on.
func (s *ClipService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if on, _ := s.store.GetSetting(ctx, settingClipEnabled); on == "1" {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.start()
	}
	return nil
}

// ServiceShutdown stops listening.
func (s *ClipService) ServiceShutdown() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop()
	return nil
}

// ClipStatus is the state of the browser extension link.
type ClipStatus struct {
	Enabled bool   `json:"enabled"`
	Running bool   `json:"running"`
	Error   string `json:"error"` // why it does not run although it is on
}

// Status returns the current state.
func (s *ClipService) Status(ctx context.Context) (ClipStatus, error) {
	on, err := s.store.GetSetting(ctx, settingClipEnabled)
	if err != nil && !errors.Is(err, store.ErrNoSetting) {
		return ClipStatus{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if on == "1" && s.srv == nil && s.err != nil { // the port may be free, the keychain open again
		s.start()
	}
	st := ClipStatus{Enabled: on == "1", Running: s.srv != nil}
	if st.Enabled && s.err != nil {
		st.Error = s.err.Error()
	}
	return st, nil
}

// SetEnabled switches the link on or off.
func (s *ClipService) SetEnabled(ctx context.Context, on bool) (ClipStatus, error) {
	v := ""
	if on {
		v = "1"
	}
	s.mu.Lock()
	if err := s.store.SetSetting(ctx, settingClipEnabled, v); err != nil {
		s.mu.Unlock()
		return ClipStatus{}, err
	}
	s.stop()
	if on {
		s.start()
	}
	s.mu.Unlock()
	return s.Status(ctx)
}

// Token returns the token to paste into the extension.
func (s *ClipService) Token() (string, error) { return s.token() }

// NewToken replaces the token: an extension with the old one is refused.
func (s *ClipService) NewToken(ctx context.Context) (ClipStatus, error) {
	if err := s.keys.Set(keyClipToken, clip.NewToken()); err != nil {
		return ClipStatus{}, i18n.NewError("svc.clipKeychain", err)
	}
	s.mu.Lock()
	if s.srv != nil {
		s.stop()
		s.start()
	}
	s.mu.Unlock()
	return s.Status(ctx)
}

// token loads the stored token and creates it on first use.
func (s *ClipService) token() (string, error) {
	tok, err := s.keys.Get(keyClipToken)
	if err == nil && tok != "" {
		return tok, nil
	}
	if err != nil && !errors.Is(err, llm.ErrNoKey) {
		return "", i18n.NewError("svc.clipKeychain", err)
	}
	tok = clip.NewToken()
	if err := s.keys.Set(keyClipToken, tok); err != nil {
		return "", i18n.NewError("svc.clipKeychain", err)
	}
	return tok, nil
}

// start and stop run with mu held.
func (s *ClipService) start() {
	s.stop()
	tok, err := s.token()
	if err != nil {
		s.err = err
		return
	}
	srv, _, err := clip.Start(s.port, tok, s.add)
	if err != nil {
		s.err = i18n.NewError("svc.clipPort", s.port, err)
		var t *time.Timer
		t = time.AfterFunc(clipRetry, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.retry == t { // not switched off or started meanwhile
				s.start()
			}
		})
		s.retry = t
		return
	}
	s.srv, s.err = srv, nil
}

func (s *ClipService) stop() {
	if s.srv != nil {
		s.srv.Stop()
	}
	if s.retry != nil {
		s.retry.Stop()
	}
	s.srv, s.err, s.retry = nil, nil, nil
}

func (s *ClipService) add(ctx context.Context, p clip.Page) (clip.Added, error) {
	res, err := s.pipe.AddPage(ctx, p.URL, p.HTML)
	if err != nil {
		return clip.Added{}, err
	}
	rescanAdded(ctx, s.store, res.Created)
	if s.Emit != nil {
		s.Emit(res)
	}
	return clip.Added{Title: res.Title, Company: res.Company, Created: res.Created}, nil
}
