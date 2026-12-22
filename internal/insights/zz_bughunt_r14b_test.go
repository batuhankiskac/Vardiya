package insights

import (
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// 01:00 in Turkey on 23 December: the deadline of the 22nd has passed, the one
// of the 23rd is today.
func TestBughuntR14BClosingAfterMidnight(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("TRT", 3*3600)
	defer func() { time.Local = old }()
	now := time.Date(2026, 12, 23, 1, 0, 0, 0, time.Local)
	day := func(d int) string {
		return model.FormatTime(model.EndOfDay(time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC)))
	}
	rep := Market([]store.InsightRow{{ID: 1, Title: "gone", DeadlineAt: day(22)}, {ID: 2, Title: "today", DeadlineAt: day(23)}}, now)
	for _, c := range rep.Closing {
		if c.ID == 1 {
			t.Errorf("passed deadline listed as closing in %d days", c.DaysLeft)
		}
		if c.ID == 2 && c.DaysLeft != 0 {
			t.Errorf("deadline of today: %d days left", c.DaysLeft)
		}
	}
	if rep.ClosingSoon != 1 {
		t.Errorf("closing soon = %d, want 1", rep.ClosingSoon)
	}
}

func TestBughuntR14BRecount(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	skills := []string{"Go", "Golang", "JS", "JavaScript", "Excel", "MS Excel", "Quux", "Zonk", "SAP"}
	canon := map[string]string{"Go": "go", "Golang": "go", "JS": "javascript", "JavaScript": "javascript", "Excel": "excel", "MS Excel": "excel", "Quux": "quux", "Zonk": "zonk", "SAP": "sap"}
	states := []string{"new", "saved", "preparing", "applied", "interview", "offer", "rejected", "hidden"}
	for it := 0; it < 300; it++ {
		var rows []store.InsightRow
		var fj []store.FunnelJob
		n := r.Intn(60)
		req, any_, week, tot := map[string]int{}, map[string]int{}, map[string][12]int{}, [12]int{}
		with := 0
		applied, resp := 0, 0
		cand := map[int][2]int{}
		for i := 0; i < n; i++ {
			fs := now.Add(-time.Duration(r.Intn(100*24)) * time.Hour)
			row := store.InsightRow{ID: int64(i), FirstSeenAt: model.FormatTime(fs)}
			q, a := map[string]bool{}, map[string]bool{}
			for k := r.Intn(4); k > 0; k-- {
				s := skills[r.Intn(len(skills))]
				row.SkillsRequired = append(row.SkillsRequired, s)
				q[canon[s]], a[canon[s]] = true, true
			}
			for k := r.Intn(3); k > 0; k-- {
				s := skills[r.Intn(len(skills))]
				row.SkillsNice = append(row.SkillsNice, s)
				a[canon[s]] = true
			}
			rows = append(rows, row)
			w := -1
			for b := 0; b < 12; b++ {
				from := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -7*(11-b))
				if !fs.Before(from) && fs.Before(from.AddDate(0, 0, 7)) {
					w = b
				}
			}
			if len(a) > 0 {
				with++
				if w >= 0 {
					tot[w]++
				}
			}
			for s := range a {
				any_[s]++
				if w >= 0 {
					x := week[s]
					x[w]++
					week[s] = x
				}
			}
			for s := range q {
				req[s]++
			}
			j := store.FunnelJob{UserState: states[r.Intn(8)], Source: "s", RoleCategory: "r"}
			for k := r.Intn(3); k > 0; k-- {
				j.HistoryStates = append(j.HistoryStates, states[r.Intn(8)])
			}
			if r.Intn(3) > 0 {
				j.MatchScore = new(float64(r.Intn(1001)) / 10)
			}
			fj = append(fj, j)
			has := func(s string) bool {
				for _, h := range append([]string{j.UserState}, j.HistoryStates...) {
					if h == s {
						return true
					}
				}
				return false
			}
			if has("applied") {
				applied++
				pos := has("interview") || has("offer")
				if pos || has("rejected") {
					resp++
				}
				if j.MatchScore != nil {
					for th := 40; th <= 90; th += 5 {
						if *j.MatchScore >= float64(th) {
							c := cand[th]
							c[0]++
							if pos {
								c[1]++
							}
							cand[th] = c
						}
					}
				}
			}
		}
		d := Demand(rows, NewNormalizer(), nil, now)
		if d.WithSkills != with || fmt.Sprint(d.WeekTotals) != fmt.Sprint(tot) || len(d.Skills) != len(any_) {
			t.Fatalf("totals %+v want %d %v", d, with, tot)
		}
		for _, s := range d.Skills {
			if s.Count != any_[s.Key] || s.Required != req[s.Key] || s.Nice != s.Count-s.Required || fmt.Sprint(s.Weekly) != fmt.Sprint(week[s.Key]) {
				t.Fatalf("skill %+v want %d %d %v", s, any_[s.Key], req[s.Key], week[s.Key])
			}
		}
		f := Funnel(fj)
		if f.Totals.Applied != applied || (applied > 0 && f.Totals.ResponseRate != float64(resp)/float64(applied)) {
			t.Fatalf("funnel %+v want %d %d", f.Totals, applied, resp)
		}
		best, rate := -1, 0.0
		for _, c := range f.ThresholdAdvice.Candidates {
			w := cand[c.Threshold]
			if c.Sample != w[0] || c.InterviewOrOffer != w[1] {
				t.Fatalf("candidate %+v want %v", c, w)
			}
			if w[0] >= FunnelMinSample && float64(w[1])/float64(w[0]) > rate {
				best, rate = c.Threshold, float64(w[1])/float64(w[0])
			}
		}
		if rec := f.ThresholdAdvice.Recommended; (rec == nil) != (best < 0) || rec != nil && *rec != best {
			t.Fatalf("recommended %v want %d", rec, best)
		}
	}
}
