package services

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/programs"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
	"github.com/batuhankiskac/vardiya/internal/tracker"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// ProgramView is one program as the Programlar screen shows it.
type ProgramView struct {
	Program     programs.Program     `json:"program"`
	Tracking    programs.Tracking    `json:"tracking"`
	Window      programs.Window      `json:"window"` // current or next window (possibly estimated)
	State       programs.State       `json:"state"`  // where today falls relative to Window
	Eligibility programs.Eligibility `json:"eligibility"`
	OpenNow     bool                 `json:"openNow"` // its page has opened this season
}

// ProgramInput is the "Program ekle" form.
type ProgramInput struct {
	Company    string        `json:"company"`
	Name       string        `json:"name"`
	Type       programs.Type `json:"type"`
	Classes    []int         `json:"classes"`
	NewGradOK  bool          `json:"newGradOk"`
	Location   string        `json:"location"`
	StartMonth int           `json:"startMonth"`
	EndMonth   int           `json:"endMonth"`
	URL        string        `json:"url"`
	Notes      string        `json:"notes"`
}

// ProgramLink says an inbox job belongs to a tracked program.
type ProgramLink struct {
	ProgramID int64  `json:"programId"`
	Company   string `json:"company"`
	Name      string `json:"name"`
	Status    string `json:"status"` // programs.Status*
}

// ProgramCheckInterval is how often the program tick loop runs (reminders and
// tracked-page checks). It is its own constant (not the tracker's): the loops
// are independent and must not change rhythm together. How often one program's
// page is actually re-fetched is a separate limit, programs.CheckEvery.
const ProgramCheckInterval = time.Hour

// ProgramsService serves the Programlar screen, the daily "Açıldı mı?" check
// and the program reminders.
type ProgramsService struct {
	repo    *programs.Repo
	store   *store.Store
	profile func() (*profile.Profile, error)
	fetcher *webfetch.Fetcher
	// Send shows a native notification; main points it at the tracker's
	// notifier so programs share its permission handling. Nil disables popups.
	Send func(tracker.Notice) error
	// Quiet reports the user's quiet hours (set by main; nil = none).
	Quiet func() bool
}

// NewProgramsService binds the service.
func NewProgramsService(st *store.Store, load func() (*profile.Profile, error), f *webfetch.Fetcher) *ProgramsService {
	return &ProgramsService{repo: &programs.Repo{DB: st.DB()}, store: st, profile: load, fetcher: f}
}

// ServiceStartup syncs the seed list, then checks reminders and tracked pages
// shortly after launch and hourly after (live page checks are limited to one
// per program per day inside the Checker).
func (s *ProgramsService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	seed, err := programs.Seed()
	if err != nil {
		return err
	}
	if err := s.repo.SyncSeed(ctx, seed, time.Now()); err != nil {
		// A full or locked disk: the list of the last start is still there, and an
		// error here would end the app.
		slog.Error("programs: list not refreshed", "err", err)
	}
	go func() {
		select {
		case <-time.After(30 * time.Second):
		case <-ctx.Done():
			return
		}
		tick := time.NewTicker(ProgramCheckInterval)
		defer tick.Stop()
		for {
			s.tick(ctx)
			select {
			case <-tick.C:
			case <-ctx.Done():
				return
			}
		}
	}()
	return nil
}

func (s *ProgramsService) checker() *programs.Checker {
	send := s.Send
	if s.Quiet != nil && s.Quiet() {
		send = nil // pages are read, the notices follow on the first tick after
	}
	return &programs.Checker{
		Repo:         s.repo,
		Notified:     s.store.Notified,
		MarkNotified: s.store.MarkNotified,
		Fetch: func(ctx context.Context, url string) (string, error) {
			pg, err := s.fetcher.FetchPage(ctx, url)
			return pg.HTML, err
		},
		Send: send,
	}
}

// ProgramsEnabled reports whether the Programlar screen applies: talent
// programs are for students and new graduates (profile.StudentMode). The UI
// hides the nav item when false; stored programs are kept. An unreadable
// profile counts as enabled.
func (s *ProgramsService) ProgramsEnabled() bool {
	if s.profile == nil {
		return true
	}
	pr, err := s.profile()
	if err != nil {
		return true
	}
	return pr.StudentMode(time.Now())
}

func (s *ProgramsService) tick(ctx context.Context) {
	if !s.ProgramsEnabled() {
		return // reminders and page checks are student-only
	}
	c := s.checker()
	if _, err := c.SendReminders(ctx); err != nil {
		slog.Warn("program reminders", "err", err)
	}
	if _, err := c.Run(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("program check", "err", err)
	}
}

func (s *ProgramsService) person() programs.Person {
	if s.profile == nil {
		return programs.Person{}
	}
	pr, err := s.profile()
	if err != nil {
		return programs.Person{}
	}
	return programs.PersonFrom(pr, time.Now())
}

func (s *ProgramsService) view(p programs.Program, tr programs.Tracking, who programs.Person, now time.Time) ProgramView {
	w := programs.NextWindow(p, now)
	p.Notes = programs.NotesIn(i18n.Current(), p)
	return ProgramView{Program: p, Tracking: tr, Window: w, State: w.StateAt(now), Eligibility: programs.Check(p, who), OpenNow: programs.SeenOpen(p, tr, now)}
}

// List returns every program with window, tracking and eligibility.
func (s *ProgramsService) List(ctx context.Context) ([]ProgramView, error) {
	ps, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	tr, err := s.repo.Trackings(ctx)
	if err != nil {
		return nil, err
	}
	who, now := s.person(), time.Now()
	out := make([]ProgramView, 0, len(ps))
	for _, p := range ps {
		out = append(out, s.view(p, tr[p.ID], who, now))
	}
	return out, nil
}

// Track starts following a program; leadDays is how long before the expected
// opening reminders start (0 = default 14).
func (s *ProgramsService) Track(ctx context.Context, id int64, leadDays int) error {
	if err := s.repo.Track(ctx, id, leadDays, time.Now()); err != nil {
		return err
	}
	// Remind right away if the window is already inside the lead time.
	if _, err := s.checker().SendReminders(ctx); err != nil {
		slog.Warn("program reminders", "err", err)
	}
	return nil
}

// Untrack stops following a program.
func (s *ProgramsService) Untrack(ctx context.Context, id int64) error {
	return s.repo.Untrack(ctx, id)
}

// SetWindow records an application window the user read from an official
// announcement (verified). Both dates empty removes the year's window.
func (s *ProgramsService) SetWindow(ctx context.Context, id int64, year int, open, closeDate string) error {
	return s.repo.SetWindow(ctx, id, programs.Window{Year: year, Open: strings.TrimSpace(open), Close: strings.TrimSpace(closeDate)})
}

// Add creates a user program.
func (s *ProgramsService) Add(ctx context.Context, in ProgramInput) (int64, error) {
	if in.StartMonth < 0 || in.StartMonth > 12 || in.EndMonth < 0 || in.EndMonth > 12 {
		return 0, i18n.NewError("svc.monthMustBeBetween1")
	}
	if u := strings.TrimSpace(in.URL); u != "" {
		if _, ok := webfetch.ValidHTTPURL(u); !ok {
			return 0, i18n.NewError("pipeline.enterAValidHttpS")
		}
	}
	p := programs.Program{
		Key:     fmt.Sprintf("user-%s-%s-%d", slug(in.Company), slug(in.Name), time.Now().Unix()),
		Company: strings.TrimSpace(in.Company), Name: strings.TrimSpace(in.Name), Type: in.Type, Classes: in.Classes,
		NewGradOK: in.NewGradOK, Location: strings.TrimSpace(in.Location), StartMonth: in.StartMonth, EndMonth: in.EndMonth,
		URL: strings.TrimSpace(in.URL), Source: programs.SourceUser, Notes: strings.TrimSpace(in.Notes),
	}
	return s.repo.Add(ctx, p, time.Now())
}

// AddFromURL reads a Youthall talent-program page (schema.org Course) and adds
// it. The page's month tag becomes an estimated window.
func (s *ProgramsService) AddFromURL(ctx context.Context, rawURL string) (int64, error) {
	u, ok := webfetch.ValidHTTPURL(strings.TrimSpace(rawURL))
	if !ok {
		return 0, i18n.NewError("pipeline.enterAValidHttpS")
	}
	pg, err := s.fetcher.FetchPage(ctx, u)
	if err != nil {
		return 0, err
	}
	p, ok := programs.ParseYouthall(pg.HTML, u)
	if !ok {
		return 0, i18n.NewError("svc.noProgramInformationFoundOn")
	}
	return s.repo.Add(ctx, p, time.Now())
}

// Delete removes a program the user added (seed programs stay).
func (s *ProgramsService) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}

// CheckNow re-reads one tracked program's page right away ("Açıldı mı?").
func (s *ProgramsService) CheckNow(ctx context.Context, id int64) (ProgramView, error) {
	items, err := s.repo.TrackedPrograms(ctx)
	if err != nil {
		return ProgramView{}, err
	}
	for _, it := range items {
		if it.Program.ID != id {
			continue
		}
		if it.Program.URL == "" {
			return ProgramView{}, i18n.NewError("svc.thisProgramHasNoAddress")
		}
		if err := s.checker().CheckOne(ctx, it); err != nil {
			return ProgramView{}, err
		}
		p, err := s.repo.Get(ctx, id)
		if err != nil {
			return ProgramView{}, err
		}
		tr, err := s.repo.Trackings(ctx)
		if err != nil {
			return ProgramView{}, err
		}
		return s.view(p, tr[id], s.person(), time.Now()), nil
	}
	return ProgramView{}, i18n.NewError("svc.trackTheProgramFirst")
}

// LinkForJob returns the tracked program a posting belongs to, if any (the
// badge in the inbox detail).
func (s *ProgramsService) LinkForJob(ctx context.Context, company, title string) (*ProgramLink, error) {
	items, err := s.repo.TrackedPrograms(ctx)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	ps := make([]programs.Program, len(items))
	for i, it := range items {
		ps[i] = it.Program
	}
	best, _, ok := programs.BestMatch(ps, company, title)
	if !ok {
		return nil, nil
	}
	var st string
	for _, it := range items {
		if it.Program.ID == best.ID {
			if st = it.Tracking.Status; st == programs.StatusOpen && !programs.SeenOpen(it.Program, it.Tracking, time.Now()) {
				st = programs.StatusUnknown // the season before
			}
		}
	}
	return &ProgramLink{ProgramID: best.ID, Company: best.Company, Name: best.Name, Status: st}, nil
}

func slug(s string) string {
	k := strings.ReplaceAll(textnorm.Key(s), " ", "-")
	if len(k) > 40 {
		k = k[:40]
	}
	return k
}
