package insights

import (
	"sort"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// ClosingSoonDays is the window of the "closing soon" count.
const ClosingSoonDays = 14

// Bucket is one bar of a count chart.
type Bucket struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// ClosingJob is a job with an upcoming deadline.
type ClosingJob struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	Company    string `json:"company"`
	DeadlineAt string `json:"deadlineAt"`
	DaysLeft   int    `json:"daysLeft"`
}

// MarketReport is the "Piyasa" tab. Counts cover open, non-hidden jobs.
type MarketReport struct {
	Open        int          `json:"open"`
	NewThisWeek int          `json:"newThisWeek"` // first seen in the last 7 days
	ClosingSoon int          `json:"closingSoon"` // deadline within ClosingSoonDays
	Closing     []ClosingJob `json:"closing"`
	BySource    []Bucket     `json:"bySource"`
	ByRole      []Bucket     `json:"byRole"`
	ByType      []Bucket     `json:"byType"`
	ByCity      []Bucket     `json:"byCity"` // top 10; "" city is "Belirtilmemiş" in the UI
	ByRemote    []Bucket     `json:"byRemote"`
	Weekly      []int        `json:"weekly"` // new jobs per week, oldest first (TrendWeeks entries)
	Weeks       []string     `json:"weeks"`
}

// Market counts the open pool.
func Market(rows []store.InsightRow, now time.Time) MarketReport {
	rep := MarketReport{Weekly: make([]int, TrendWeeks), Closing: []ClosingJob{}}
	cur := WeekStart(now)
	for i := TrendWeeks - 1; i >= 0; i-- {
		rep.Weeks = append(rep.Weeks, cur.AddDate(0, 0, -7*i).Format("2006-01-02"))
	}
	src, role, typ, city, rem := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	weekAgo := now.AddDate(0, 0, -7)
	horizon := startOfDay(now).AddDate(0, 0, ClosingSoonDays+1).Add(-time.Second) // the whole last day
	for _, r := range rows {
		if r.Closed || r.UserState == string(model.StateHidden) {
			continue
		}
		rep.Open++
		src[r.Source]++
		role[r.RoleCategory]++
		typ[r.EmploymentType]++
		city[r.City]++
		rem[r.Remote]++
		fs := model.ParseTime(r.FirstSeenAt)
		if fs.After(weekAgo) {
			rep.NewThisWeek++
		}
		if wi := WeekIndex(fs, now, TrendWeeks); wi >= 0 {
			rep.Weekly[wi]++
		}
		if dl := deadline(r.DeadlineAt, now.Location()); !dl.IsZero() && !dl.Before(now) && !dl.After(horizon) {
			rep.ClosingSoon++
			rep.Closing = append(rep.Closing, ClosingJob{ID: r.ID, Title: r.Title, Company: r.Company, DeadlineAt: r.DeadlineAt,
				DaysLeft: int(startOfDay(dl).Sub(startOfDay(now)).Round(24*time.Hour) / (24 * time.Hour))})
		}
	}
	sort.Slice(rep.Closing, func(i, j int) bool { return rep.Closing[i].DeadlineAt < rep.Closing[j].DeadlineAt })
	if len(rep.Closing) > 8 {
		rep.Closing = rep.Closing[:8]
	}
	rep.BySource, rep.ByRole, rep.ByType = buckets(src, 0), buckets(role, 0), buckets(typ, 0)
	rep.ByCity, rep.ByRemote = buckets(city, 10), buckets(rem, 0)
	return rep
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// deadline parses a stored deadline (full timestamp or a bare date).
func deadline(s string, loc *time.Location) time.Time {
	if s == "" {
		return time.Time{}
	}
	if t := model.ParseTime(s); !t.IsZero() {
		return model.DeadlineEnd(t, loc)
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return model.DeadlineIn(model.EndOfDay(t), loc)
	}
	return time.Time{}
}

func buckets(m map[string]int, limit int) []Bucket {
	out := make([]Bucket, 0, len(m))
	for v, c := range m {
		out = append(out, Bucket{v, c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Value < out[j].Value
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
