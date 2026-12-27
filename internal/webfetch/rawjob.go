package webfetch

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// RawFromJobPosting maps schema.org JobPosting JSON-LD to a RawJob. Fields
// that came from the JSON-LD are listed in Structured so they are stored
// with source "jsonld". text is the page's readable text, used when the
// JSON-LD has no description.
func RawFromJobPosting(jp JobPostingLD, pageURL, text string) sources.RawJob {
	id := jp.Identifier
	if id == "" {
		id = pageURL
	}
	raw := sources.RawJob{
		SourceID: id, URL: pageURL, ApplyURL: pageURL, Title: jp.Title,
		DescriptionHTML: jp.Description, PostedAt: ldTime(jp.DatePosted), DeadlineAt: Deadline(jp.ValidThrough),
		SalaryText: jp.SalaryText, EmploymentHint: employmentHint(jp.Employment),
	}
	if strings.TrimSpace(raw.DescriptionHTML) == "" {
		raw.DescriptionHTML = TextToHTML(text)
	}
	if len(jp.Locations) > 0 {
		l := jp.Locations[0]
		raw.LocationText = placesText(jp.Locations)
		raw.CityHint, raw.CountryHint = l.City, l.Country
	}
	if jp.Remote {
		raw.RemoteHint = model.RemoteRemote
	}
	if raw.DeadlineAt != "" {
		raw.Structured = append(raw.Structured, "deadline")
	}
	if raw.EmploymentHint != "" {
		raw.Structured = append(raw.Structured, "employment_type")
	}
	if raw.CityHint != "" {
		raw.Structured = append(raw.Structured, "city")
	}
	if raw.CountryHint != "" {
		raw.Structured = append(raw.Structured, "country")
	}
	if jp.Remote {
		raw.Structured = append(raw.Structured, "remote")
	}
	return raw
}

// placesText writes the places of a posting next to each other (the first
// ones: a chain may list every shop).
func placesText(ps []PlaceLD) string {
	var out []string
	for _, p := range ps {
		s := joinNonEmpty(", ", p.City, p.Region)
		if s == "" {
			s = p.Text
		}
		if s == "" {
			s = p.Country
		}
		if s != "" && !slices.Contains(out, s) && len(out) < 10 {
			out = append(out, s)
		}
	}
	return strings.Join(out, " / ")
}

func joinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, strings.TrimSpace(p))
		}
	}
	return strings.Join(out, sep)
}

// employmentHint maps schema.org employmentType values to ours; "" when none
// of them is informative.
func employmentHint(vals []string) model.EmploymentType {
	// Sites also write "Full-time", "FULLTIME" and "FULL_TIME, PART_TIME".
	text := strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToUpper(strings.Join(vals, ",")))
	has := func(s string) bool {
		s = strings.ReplaceAll(s, "_", "")
		return slices.ContainsFunc(strings.Split(text, ","), func(v string) bool { return v == s || s == "INTERN" && v == "INTERNSHIP" })
	}
	switch {
	case has("INTERN"):
		return model.EmploymentInternship
	case has("FULL_TIME"):
		return model.EmploymentFullTime
	case has("PART_TIME"):
		return model.EmploymentPartTime
	case has("CONTRACTOR"), has("TEMPORARY"):
		return model.EmploymentContract
	}
	return ""
}

// reWholeDay: midnight, or the last minute without a real zone, stands for a
// whole day. It recognizes the ISO shapes schema.org JSON-LD uses; board
// timestamps have their own recognizer (sources.reWholeDay, which also takes
// bare dates and " UTC" words but no 23:59). The patterns stay per-domain on
// purpose: merging them would change which strings parse on both sides. What
// a whole-day deadline means is one rule, in model (IsDateOnly, EndOfDay).
var reWholeDay = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})[T ](00:00(:00(\.0+)?)?(Z|[+-]\d{2}:?\d{2})?|23:59(:\d{2}(\.\d+)?)?(Z|\+00:?00)?)$`)

// Deadline is ldTime for the last day of a posting: such a value becomes the
// bare date (midnight UTC), which collect.Normalize moves to the end of that
// day (model.EndOfDay via model.IsDateOnly).
func Deadline(s string) string {
	if m := reWholeDay.FindStringSubmatch(strings.TrimSpace(s)); m != nil {
		s = m[1]
	}
	return ldTime(s)
}

// ldTime converts a schema.org date or datetime to model.TimeFormat ("" if unparsable).
func ldTime(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 10 && s[10] == ' ' {
		s = s[:10] + "T" + s[11:]
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z0700", "2006-01-02T15:04Z07:00", "2006-01-02T15:04Z0700",
		"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return model.FormatTime(t)
		}
	}
	return ""
}

// TextToHTML wraps each non-empty line in a paragraph (escaped).
func TextToHTML(text string) string {
	var sb strings.Builder
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			sb.WriteString("<p>" + html.EscapeString(l) + "</p>")
		}
	}
	return sb.String()
}
