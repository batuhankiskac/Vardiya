package insights

import (
	"context"
	"math"
	"sort"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/salary"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Plausible monthly TRY (gross-equivalent) range; figures outside it are
// almost certainly mis-parsed ("45" read as pay, an annual sum read as
// monthly) and are left out of the statistics.
const (
	minPlausibleTRY = 10000.0
	maxPlausibleTRY = 2000000.0
	// salaryJobsPerGroup is how many postings back each number.
	salaryJobsPerGroup = 6
	// salaryMaxGroups caps the rows of each table.
	salaryMaxGroups = 12
	// minForIQR is the sample size from which the interquartile range is shown.
	minForIQR = 4
)

// SalaryJob is one posting behind a statistic.
type SalaryJob struct {
	ID      int64   `json:"id"`
	Title   string  `json:"title"`
	Company string  `json:"company"`
	City    string  `json:"city"`
	Text    string  `json:"text"`    // the pay text as the posting wrote it
	Monthly float64 `json:"monthly"` // monthly gross-equivalent midpoint
	Net     *bool   `json:"net"`
	Period  string  `json:"period"`
}

// SalaryGroup is the statistic of one role or city (or, for foreign pay, one
// role in one currency). Amounts are monthly gross-equivalents in Currency.
type SalaryGroup struct {
	Key      string      `json:"key"` // role category or city; "" = unknown
	Currency string      `json:"currency"`
	Count    int         `json:"count"`
	Median   float64     `json:"median"`
	P25      float64     `json:"p25"`
	P75      float64     `json:"p75"`
	Min      float64     `json:"min"`
	Max      float64     `json:"max"`
	HasIQR   bool        `json:"hasIqr"` // enough postings for P25/P75 (else show Min–Max)
	Jobs     []SalaryJob `json:"jobs"`
}

// SalaryReport is the "Maaşlar" tab.
type SalaryReport struct {
	Scope        string        `json:"scope"`
	TopN         int           `json:"topN"`
	Jobs         int           `json:"jobs"`         // jobs in scope
	WithPay      int           `json:"withPay"`      // of those, jobs with a readable amount
	Coverage     float64       `json:"coverage"`     // WithPay / Jobs, 0-1
	Used         int           `json:"used"`         // pay figures that entered a statistic
	NetConverted int           `json:"netConverted"` // TRY figures stated net, converted to gross
	Dropped      int           `json:"dropped"`      // implausible TRY figures left out
	ByRole       []SalaryGroup `json:"byRole"`
	ByCity       []SalaryGroup `json:"byCity"`
	Foreign      []SalaryGroup `json:"foreign"` // non-TRY pay, per currency and role
	MinWageYear  int           `json:"minWageYear"`
	MinWageNet   float64       `json:"minWageNet"`
}

type salaryPoint struct {
	job  SalaryJob
	role string
	city string
	cur  string
}

// Salary builds the report for the jobs of a scope. rows are the insight rows
// (scoping), pay is the parsed-salary table keyed by job id.
func Salary(rows []store.InsightRow, pay map[int64]store.SalaryRow, scope string, prefs *profile.Preferences, topN int) SalaryReport {
	if scope == "" {
		scope = ScopePrefs
	}
	sel := SelectJobs(rows, scope, prefs, topN)
	rep := SalaryReport{Scope: scope, TopN: topN, Jobs: len(sel), MinWageYear: salary.MinimumWageYear, MinWageNet: salary.MinimumWageNetMonthly,
		ByRole: []SalaryGroup{}, ByCity: []SalaryGroup{}, Foreign: []SalaryGroup{}}
	if scope == ScopeTop && rep.TopN <= 0 {
		rep.TopN = DefaultTopN
	}
	var pts []salaryPoint
	for _, r := range sel {
		p, ok := pay[r.ID]
		if !ok {
			continue
		}
		rep.WithPay++
		lo, hi := salary.ToMonthly(p.Min, p.Period), salary.ToMonthly(p.Max, p.Period)
		mid := (lo + hi) / 2
		if p.Currency == salary.TRY {
			if p.Net != nil && *p.Net {
				mid *= salary.NetToGross
			}
			if mid < minPlausibleTRY || mid > maxPlausibleTRY {
				rep.Dropped++
				continue
			}
			if p.Net != nil && *p.Net {
				rep.NetConverted++
			}
		} else if mid <= 0 {
			rep.Dropped++
			continue
		}
		rep.Used++
		pts = append(pts, salaryPoint{
			job:  SalaryJob{ID: p.ID, Title: p.Title, Company: p.Company, City: p.City, Text: p.Text, Monthly: math.Round(mid), Net: p.Net, Period: p.Period},
			role: r.RoleCategory, city: r.City, cur: p.Currency,
		})
	}
	if rep.Jobs > 0 {
		rep.Coverage = float64(rep.WithPay) / float64(rep.Jobs)
	}
	var try []salaryPoint
	foreign := map[string][]salaryPoint{} // currency|role
	for _, p := range pts {
		if p.cur == salary.TRY {
			try = append(try, p)
		} else {
			foreign[p.cur+"|"+p.role] = append(foreign[p.cur+"|"+p.role], p)
		}
	}
	rep.ByRole = groupSalaries(try, salary.TRY, func(p salaryPoint) string { return p.role }, false)
	rep.ByCity = groupSalaries(try, salary.TRY, func(p salaryPoint) string { return p.city }, true)
	for _, cur := range []string{salary.USD, salary.EUR, salary.GBP} {
		var in []salaryPoint
		for _, p := range pts {
			if p.cur == cur {
				in = append(in, p)
			}
		}
		rep.Foreign = append(rep.Foreign, groupSalaries(in, cur, func(p salaryPoint) string { return p.role }, false)...)
	}
	return rep
}

// groupSalaries builds one group per key, most postings first. skipEmpty
// drops the unknown ("" key) group (cities: remote jobs have none).
func groupSalaries(pts []salaryPoint, cur string, key func(salaryPoint) string, skipEmpty bool) []SalaryGroup {
	by := map[string][]salaryPoint{}
	for _, p := range pts {
		k := key(p)
		if k == "" && skipEmpty {
			continue
		}
		by[k] = append(by[k], p)
	}
	out := []SalaryGroup{}
	for k, ps := range by {
		vals := make([]float64, len(ps))
		for i, p := range ps {
			vals[i] = p.job.Monthly
		}
		sort.Float64s(vals)
		g := SalaryGroup{Key: k, Currency: cur, Count: len(ps), Median: percentile(vals, 0.5), Min: vals[0], Max: vals[len(vals)-1], HasIQR: len(vals) >= minForIQR}
		if g.HasIQR {
			g.P25, g.P75 = percentile(vals, 0.25), percentile(vals, 0.75)
		}
		sort.SliceStable(ps, func(i, j int) bool { return ps[i].job.Monthly > ps[j].job.Monthly })
		for i := 0; i < len(ps) && i < salaryJobsPerGroup; i++ {
			g.Jobs = append(g.Jobs, ps[i].job)
		}
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Key < out[j].Key
	})
	if len(out) > salaryMaxGroups {
		out = out[:salaryMaxGroups]
	}
	return out
}

// percentile of an ascending slice, linear interpolation between ranks.
func percentile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	pos := q * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	return math.Round(sorted[lo] + (sorted[hi]-sorted[lo])*(pos-float64(lo)))
}

// Salary builds the "Maaşlar" report for a scope ("prefs" | "top" | "all").
func (e *Engine) Salary(ctx context.Context, scope string, topN int) (SalaryReport, error) {
	rows, err := e.Store.InsightRows(ctx, "")
	if err != nil {
		return SalaryReport{}, err
	}
	pay, err := e.Store.SalaryRows(ctx)
	if err != nil {
		return SalaryReport{}, err
	}
	var prefs *profile.Preferences
	if e.Profile != nil {
		if p, err := e.Profile(); err == nil && p != nil && !p.Empty() {
			prefs = &p.Preferences
		}
	}
	return Salary(rows, pay, scope, prefs, topN), nil
}
