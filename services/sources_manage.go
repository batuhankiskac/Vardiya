package services

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// settingAutoRefreshHours is the settings key of the scheduled refresh
// interval in hours; "" or "0" means off.
const settingAutoRefreshHours = "sources.auto_refresh_hours"

// maxAutoRefreshHours caps the interval so a typo cannot disable refreshing
// for months while the UI still claims it is on.
const maxAutoRefreshHours = 24 * 7

// userATS lists the ATS types a user may add a company for (the adapters that
// need only a board slug).
var userATS = map[model.ATS]bool{
	model.ATSGreenhouse: true, model.ATSLever: true, model.ATSAshby: true,
	model.ATSWorkable: true, model.ATSSmartRecruiters: true, model.ATSRecruitee: true,
}

// SetSourceEnabled switches one source on or off for "fetch all" and
// scheduled runs. A disabled source can still be fetched explicitly.
func (s *SourceService) SetSourceEnabled(ctx context.Context, slug string, enabled bool) error {
	return s.store.SetCompanyDisabled(ctx, slug, !enabled)
}

// SetSourceConfig stores the keyword filter and sub-queries of a source. Lines
// are trimmed; empty lines are dropped. Takes effect on the next fetch.
func (s *SourceService) SetSourceConfig(ctx context.Context, slug string, keywords, queries []string) error {
	return s.store.SetCompanyConfig(ctx, slug, cleanLines(keywords), cleanLines(queries))
}

func cleanLines(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, l := range in {
		l = strings.Join(strings.Fields(l), " ")
		if l == "" || seen[strings.ToLower(l)] {
			continue
		}
		seen[strings.ToLower(l)] = true
		out = append(out, l)
	}
	return out
}

var reBoard = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,80}$`)

func userCompany(name string, ats model.ATS, board, region string) (model.Company, error) {
	name, board, region = strings.TrimSpace(name), strings.TrimSpace(board), strings.ToLower(strings.TrimSpace(region))
	if !userATS[ats] {
		return model.Company{}, fmt.Errorf("desteklenmeyen ATS: %q", ats)
	}
	if !reBoard.MatchString(board) {
		return model.Company{}, errors.New("pano adı (slug) yalnızca harf, rakam, nokta, tire ve alt çizgi içerebilir")
	}
	if region != "" && region != "eu" {
		return model.Company{}, errors.New("bölge boş ya da \"eu\" olmalı")
	}
	if name == "" {
		name = board
	}
	slug := "u-" + strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(textnorm.Fold(board), "-"), "-")
	return model.Company{Slug: slug, Name: name, ATS: ats, Board: board, Region: region, Countries: []string{},
		Keywords: []string{}, Queries: []string{}, Note: "Elle eklendi", UserAdded: true}, nil
}

// TestCompany fetches a board once (nothing is stored) so the user can check
// an ATS type + slug before adding it.
func (s *SourceService) TestCompany(ctx context.Context, ats model.ATS, board, region string) (collect.ProbeResult, error) {
	co, err := userCompany("", ats, board, region)
	if err != nil {
		return collect.ProbeResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	return s.collector.Probe(ctx, co)
}

// AddCompany adds a user company and returns its slug. It does not fetch.
func (s *SourceService) AddCompany(ctx context.Context, name string, ats model.ATS, board, region string) (string, error) {
	co, err := userCompany(name, ats, board, region)
	if err != nil {
		return "", err
	}
	if err := s.store.AddUserCompany(ctx, co); err != nil {
		if errors.Is(err, store.ErrBadSource) {
			return "", errors.New("bu pano zaten ekli")
		}
		return "", err
	}
	return co.Slug, nil
}

// RemoveCompany deletes a user-added company (curated ones can only be
// switched off).
func (s *SourceService) RemoveCompany(ctx context.Context, slug string) error {
	return s.store.RemoveUserCompany(ctx, slug)
}

// AutoRefreshHours returns the scheduled refresh interval (0 = off).
func (s *SourceService) AutoRefreshHours(ctx context.Context) (int, error) {
	v, err := s.store.GetSetting(ctx, settingAutoRefreshHours)
	if errors.Is(err, store.ErrNoSetting) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n, _ := strconv.Atoi(v)
	return max(0, min(n, maxAutoRefreshHours)), nil
}

// SetAutoRefreshHours sets the scheduled refresh interval in hours while the
// app runs (0 = off).
func (s *SourceService) SetAutoRefreshHours(ctx context.Context, hours int) error {
	if hours < 0 || hours > maxAutoRefreshHours {
		return fmt.Errorf("aralık 0 ile %d saat arasında olmalı", maxAutoRefreshHours)
	}
	return s.store.SetSetting(ctx, settingAutoRefreshHours, strconv.Itoa(hours))
}

// startScheduler runs the auto-refresh loop until ctx ends. The interval is
// read on every tick so a change in the UI applies without a restart; the
// clock starts when the app starts or when the last run (manual or
// scheduled) finished, whichever is later.
func (s *SourceService) startScheduler(ctx context.Context) {
	go func() {
		last := time.Now()
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			p := s.collector.Progress()
			if p.Running || s.ytRunning.Load() {
				last = time.Now()
				continue
			}
			if fin, err := time.Parse(model.TimeFormat, p.FinishedAt); err == nil && fin.After(last) {
				last = fin
			}
			h, err := s.AutoRefreshHours(ctx)
			if err != nil || h <= 0 || time.Since(last) < time.Duration(h)*time.Hour {
				continue
			}
			last = time.Now()
			if err := s.FetchAll(); err != nil {
				continue
			}
			s.waitIdle(ctx)
			_ = s.FetchYouthall()
		}
	}()
}

// waitIdle blocks until the collector is no longer running.
func (s *SourceService) waitIdle(ctx context.Context) {
	for range 3 { // let the goroutine started by FetchAll flip Running
		if s.collector.Progress().Running {
			break
		}
		time.Sleep(time.Second)
	}
	for s.collector.Progress().Running {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
