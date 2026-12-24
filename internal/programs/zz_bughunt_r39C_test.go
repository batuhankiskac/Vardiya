package programs

import (
	"context"
	"errors"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// Three years of a tracked programme that opens once or twice a year (PG-15:
// every opening is announced, a second one in the same calendar year too).
// The page fails, says nothing for a day or drops its button for a while (the
// button coming back counts as a new opening), notices are held back or fail,
// the computer is off for days. Every season is announced at least once and no
// opening is announced twice.
func TestBughuntR39CProgrammeYears(t *testing.T) {
	ctx := context.Background()
	for seed := int64(1); seed <= 4 && !t.Failed(); seed++ {
		r := rand.New(rand.NewSource(seed))
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		start := time.Date(2027, 1, 4, 9, 0, 0, 0, time.FixedZone("TRT", 3*3600))
		type season struct {
			from, to time.Time
			told     int // notices attributed to this season
			openings int // flips to open the checker saw in this season
		}
		var seasons []*season
		for from := start.AddDate(0, 0, 3+r.Intn(60)); from.Before(start.AddDate(3, 0, 0)); from = from.AddDate(0, 0, 100+r.Intn(260)) {
			seasons = append(seasons, &season{from: from, to: from.AddDate(0, 0, 20+r.Intn(30))})
		}
		now, page, quiet, broken := start, "", false, false
		var log []string
		at := func(d time.Time) *season { // the season on, or over, at d
			var last *season
			for _, s := range seasons {
				if !s.from.After(d) {
					last = s
				}
			}
			return last
		}
		atDay := func(d time.Time) *season { // the season containing d's calendar day
			var last *season
			dd := contract.DayStart(d)
			for _, s := range seasons {
				if !contract.DayStart(s.from).After(dd) {
					last = s
				}
			}
			return last
		}
		repo := &Repo{DB: st.DB()}
		id, err := repo.Add(ctx, Program{Key: "k", Company: "Acme", Name: "Staj", Type: TypeSummer, URL: "https://example.com/p", Source: SourceUser}, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.Track(ctx, id, 14, now); err != nil {
			t.Fatal(err)
		}
		c := &Checker{Repo: repo, Notified: st.Notified, MarkNotified: st.MarkNotified, Now: func() time.Time { return now },
			Fetch: func(context.Context, string) (string, error) {
				if page == "" {
					return "", errors.New("timeout")
				}
				return page, nil
			}}
		send := func(n tracker.Notice) error {
			if broken {
				return errors.New("no permission")
			}
			log = append(log, now.Format("2006-01-02 ")+n.Key)
			if s := at(now); s == nil || now.After(s.to.AddDate(0, 0, 14)) {
				t.Errorf("seed %d %s: %s without an opening", seed, now.Format("2006-01-02"), n.Key)
			} else {
				s.told++
			}
			return nil
		}
		glitch := 0
		lastSeen := ""
		for now.Before(start.AddDate(3, 0, 0)) {
			s := at(now)
			page = `<p>Başvurular sona erdi.</p>`
			if s != nil && now.Before(s.to) {
				page = `<a href="/apply">Başvur</a>`
				if glitch == 0 && r.Intn(25) == 0 {
					glitch = 1 + r.Intn(3)
				}
			}
			if glitch > 0 { // closed for some days in the middle
				glitch--
				page = `<p>Başvurular kapandı.</p>`
			}
			switch r.Intn(12) {
			case 0:
				page = ""
			case 1:
				page = `<h1>Bakım</h1>`
			}
			broken = r.Intn(6) == 0
			for _, h := range []int{2, 9, 14} {
				now = time.Date(now.Year(), now.Month(), now.Day(), h, 0, 0, 0, now.Location())
				quiet = h < 8
				c.Send = send
				if quiet {
					c.Send = nil
				}
				_, _ = c.SendReminders(ctx)
				_, _ = c.Run(ctx)
			}
			// Count the openings the checker saw (at most one check runs per
			// day, so the daily poll misses no flip).
			tr, err := repo.Trackings(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if t0 := tr[id]; t0.ChangedAt != lastSeen {
				lastSeen = t0.ChangedAt
				if t0.Status == StatusOpen {
					// Attribute by calendar day: a flip seen at 02:00 on the
					// season's first day still belongs to that season.
					day := model.ParseTime(t0.ChangedAt).In(now.Location())
					if s := atDay(day); s == nil {
						t.Errorf("seed %d: opening seen on %s outside any season", seed, day.Format("2006-01-02"))
					} else {
						s.openings++
					}
				}
			}
			now = now.AddDate(0, 0, 1)
			if r.Intn(30) == 0 {
				now = now.AddDate(0, 0, r.Intn(5))
			}
		}
		for _, s := range seasons {
			if s.told == 0 && s.to.Before(now) {
				t.Errorf("seed %d: nobody was told of the opening %s to %s: %s", seed, s.from.Format("2006-01-02"), s.to.Format("2006-01-02"), strings.Join(log, ", "))
			}
			if s.told > s.openings {
				t.Errorf("seed %d: %d notices for %d openings of %s to %s (an opening announced twice?): %s", seed, s.told, s.openings, s.from.Format("2006-01-02"), s.to.Format("2006-01-02"), strings.Join(log, ", "))
			}
		}
		st.Close()
	}
}
