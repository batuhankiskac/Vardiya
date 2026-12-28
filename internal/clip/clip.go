// Package clip receives the posting page the user has open in the browser. The
// Vardiya browser extension sends it to a small HTTP server that listens on
// the loopback address only and only while the user has switched it on.
//
// Every website the user visits can also reach a loopback port, so a request
// has to pass all of these: the Host names this server (no DNS rebinding), the
// Origin is a browser extension (no website), and the token the user copied
// into the extension matches. No CORS header is ever sent.
package clip

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// Port is fixed: the extension's manifest names it.
	Port = 47821
	// TokenHeader carries the token.
	TokenHeader = "X-Vardiya-Token"
	// maxBody bounds one page; the extension leaves scripts and styles out.
	maxBody = 4 << 20
)

// Page is what the extension sends.
type Page struct {
	URL  string `json:"url"`
	HTML string `json:"html"`
}

// Added is the answer to a page that became a job.
type Added struct {
	Title   string `json:"title"`
	Company string `json:"company"`
	Created bool   `json:"created"` // false: the posting was already in the pool
}

// Handler serves POST /clip. Add stores the page; its error text is shown to
// the user in the extension.
type Handler struct {
	Token string
	Host  string // host:port this server answers to
	Add   func(ctx context.Context, p Page) (Added, error)

	one sync.Mutex // pages are stored one after the other
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Host != h.Host:
		refuse(w, http.StatusForbidden, "host")
		return
	case !fromExtension(r.Header.Get("Origin")):
		refuse(w, http.StatusForbidden, "origin")
		return
	case r.URL.Path != "/clip":
		refuse(w, http.StatusNotFound, "path")
		return
	case r.Method != http.MethodPost:
		refuse(w, http.StatusMethodNotAllowed, "method")
		return
	case h.Token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get(TokenHeader)), []byte(h.Token)) != 1:
		refuse(w, http.StatusUnauthorized, "token")
		return
	}
	var p Page
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&p); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			refuse(w, http.StatusRequestEntityTooLarge, "size")
			return
		}
		refuse(w, http.StatusBadRequest, "body")
		return
	}
	h.one.Lock()
	defer h.one.Unlock()
	// Closing the popup aborts the request; the page is stored all the same.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	defer cancel()
	res, err := h.Add(ctx, p)
	if err != nil {
		answer(w, http.StatusUnprocessableEntity, map[string]string{"code": "page", "error": err.Error()})
		return
	}
	answer(w, http.StatusOK, res)
}

// fromExtension reports whether a page of a browser extension made the
// request. Browsers set Origin themselves; a website cannot choose it.
func fromExtension(origin string) bool {
	return strings.HasPrefix(origin, "chrome-extension://") || strings.HasPrefix(origin, "moz-extension://")
}

func refuse(w http.ResponseWriter, status int, code string) {
	answer(w, status, map[string]string{"code": code})
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// NewToken returns a random 128-bit token.
func NewToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // never fails; see crypto/rand
	return hex.EncodeToString(b)
}

// Server is the running receiver.
type Server struct {
	srv *http.Server
	ln  net.Listener
}

// Start listens on 127.0.0.1:port (0 picks a free one) until Stop.
func Start(port int, token string, add func(ctx context.Context, p Page) (Added, error)) (*Server, string, error) {
	ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, "", err
	}
	host := ln.Addr().String()
	s := &Server{srv: &http.Server{
		Handler:           &Handler{Token: token, Host: host, Add: add},
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}, ln: ln}
	go func() {
		if err := s.srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			slog.Error("clip server", "err", err)
		}
	}()
	return s, host, nil
}

// Stop ends the server; a page being stored gets a moment to finish.
func (s *Server) Stop() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if s.srv.Shutdown(ctx) != nil {
		_ = s.srv.Close()
	}
	_ = s.ln.Close() // Serve may not have begun: the port must be free when this returns
}
