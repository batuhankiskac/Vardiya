// Package programs models seasonal talent programs (yaz stajı, uzun dönem
// staj, MT, yeni mezun programları): companies open applications once a year,
// so the useful questions are "when will it open", "can I apply" and "is it
// open now".
//
// Invariants:
//   - Dates are never invented. A window is "verified" only when a person or
//     an official page stated it; everything derived from a previous year or
//     from a month hint is "estimated" and shown as such.
//   - Unknown never excludes: eligibility returns "unknown" when the program
//     or the profile lacks the data to decide.
package programs

import "time"

// Type is the kind of program.
type Type string

const (
	TypeSummer  Type = "summer_internship"  // yaz stajı
	TypeTerm    Type = "term_internship"    // dönem içi staj
	TypeLong    Type = "long_internship"    // uzun dönem staj
	TypeMT      Type = "management_trainee" // MT / yönetici adayı
	TypeNewGrad Type = "new_grad"           // yeni mezun programı
)

// ValidType reports whether t is a known program type.
func ValidType(t Type) bool {
	switch t {
	case TypeSummer, TypeTerm, TypeLong, TypeMT, TypeNewGrad:
		return true
	}
	return false
}

// Confidence says how a window is known.
type Confidence string

const (
	Verified  Confidence = "verified"  // a stated date (official page or the user)
	Estimated Confidence = "estimated" // projected from last year or a month hint
)

// Sources of a program row.
const (
	SourceSeed     = "seed"
	SourceYouthall = "youthall"
	SourceUser     = "user"
)

// Status is the last observed application state of a tracked program.
const (
	StatusUnknown = ""
	StatusClosed  = "closed"
	StatusOpen    = "open"
)

// DateLayout is the date format of windows (local calendar dates).
const DateLayout = "2006-01-02"

// Window is the application window of one year. Open or Close may be empty
// when only one end is known.
type Window struct {
	Year       int        `json:"year"`
	Open       string     `json:"open"`
	Close      string     `json:"close"`
	Confidence Confidence `json:"confidence"`
	Source     string     `json:"source"`
}

// Program is one seasonal talent program.
type Program struct {
	ID          int64    `json:"id"`
	Key         string   `json:"key"`
	Company     string   `json:"company"`
	Name        string   `json:"name"`
	Type        Type     `json:"type"`
	Classes     []int    `json:"classes"`     // allowed class years, empty = unknown
	NewGradOK   bool     `json:"newGradOk"`   // graduates may apply
	MinGPA      float64  `json:"minGpa"`      // 4.0 scale, 0 = none/unknown
	Departments []string `json:"departments"` // empty = any / unknown
	Location    string   `json:"location"`
	StartMonth  int      `json:"startMonth"` // typical window months (1-12), 0 = unknown
	EndMonth    int      `json:"endMonth"`
	URL         string   `json:"url"`
	Source      string   `json:"source"`
	Notes       string   `json:"notes"`
	Windows     []Window `json:"windows"`
}

// Tracking is the user's follow state of a program.
type Tracking struct {
	Tracked   bool   `json:"tracked"`
	LeadDays  int    `json:"leadDays"`
	Status    string `json:"status"`
	ApplyURL  string `json:"applyUrl"`
	CheckedAt string `json:"checkedAt"`
	ChangedAt string `json:"changedAt"`
}

// DefaultLeadDays is how many days before the estimated opening a tracked
// program starts reminding.
const DefaultLeadDays = 14

// dayStart returns local midnight of t's calendar day.
func dayStart(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// parseDate parses a window date in loc; "" or garbage yields the zero time.
func parseDate(s string, loc *time.Location) time.Time {
	t, err := time.ParseInLocation(DateLayout, s, loc)
	if err != nil {
		return time.Time{}
	}
	return t
}
