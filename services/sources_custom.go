package services

import (
	"os"

	"github.com/batuhankiskac/vardiya/internal/sources"
)

// CustomSourcesInfo describes the declarative (YAML) sources for the Sources
// screen: the user folder and one entry per definition file, broken or not.
type CustomSourcesInfo struct {
	Dir     string              `json:"dir"`
	Entries []sources.DeclEntry `json:"entries"`
}

// CustomSources returns the definition folder and what was found in it at
// startup. Files are read once per start, so edits need a restart.
func (s *SourceService) CustomSources() CustomSourcesInfo {
	info := CustomSourcesInfo{Entries: []sources.DeclEntry{}}
	if s.Declared == nil {
		return info
	}
	info.Dir = s.Declared.Dir
	info.Entries = append(info.Entries, s.Declared.Entries...)
	return info
}

// OpenCustomSourcesFolder creates the user definitions folder when missing
// and opens it in the system file manager.
func (s *SourceService) OpenCustomSourcesFolder() error {
	if s.Declared == nil || s.Declared.Dir == "" {
		return os.ErrNotExist
	}
	if err := os.MkdirAll(s.Declared.Dir, 0o755); err != nil {
		return err
	}
	return openFolder(s.Declared.Dir)
}
