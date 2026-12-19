package services

import (
	"net/url"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// SystemService exposes small OS integrations.
type SystemService struct {
	DataDir string
	Version string
}

// AppInfo is shown in the UI footer / about.
type AppInfo struct {
	Version string `json:"version"`
	DataDir string `json:"dataDir"`
}

// Info returns the app version and data directory.
func (s *SystemService) Info() AppInfo { return AppInfo{Version: s.Version, DataDir: s.DataDir} }

// OpenURL opens an http(s) link in the system browser. Other schemes are
// refused: links come from job descriptions, which are untrusted input.
func (s *SystemService) OpenURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return i18n.NewError("svc.onlyHttpSLinksCan")
	}
	app := application.Get()
	if app == nil {
		return i18n.NewError("svc.theAppIsNotReady")
	}
	return app.Browser.OpenURL(u.String())
}
