package autopilot

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// DigestWindow is the span a weekly digest covers.
const DigestWindow = 7 * 24 * time.Hour

// DigestEvent is one application or response in the digest week.
type DigestEvent struct {
	JobID   int64  `json:"jobId"`
	Title   string `json:"title"`
	Company string `json:"company"`
	State   string `json:"state"` // applied | interview | offer | rejected
	At      string `json:"at"`
}

// Digest is the content of the weekly export. It is built from local data
// only and sent nowhere: the user saves it as a file.
type Digest struct {
	From       string               `json:"from"`
	To         string               `json:"to"`
	NewJobs    int                  `json:"newJobs"`
	Threshold  int                  `json:"threshold"`
	TopMatches []MatchItem          `json:"topMatches"`
	Applied    []DigestEvent        `json:"applied"`
	Responses  []DigestEvent        `json:"responses"`
	Upcoming   []model.DeadlineItem `json:"upcoming"`
	Summary    model.WeeklySummary  `json:"summary"`
}

// BuildDigest collects the week ending at now.
func BuildDigest(ctx context.Context, st *store.Store, threshold int, now time.Time) (Digest, error) {
	from := now.Add(-DigestWindow)
	fromS := model.FormatTime(from)
	d := Digest{From: fromS, To: model.FormatTime(now), Threshold: threshold,
		Applied: []DigestEvent{}, Responses: []DigestEvent{}, Upcoming: []model.DeadlineItem{}}
	var err error
	if d.TopMatches, err = TopMatches(ctx, st, fromS, threshold, 10, false, now); err != nil {
		return d, err
	}
	if err = st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE first_seen_at >= ? AND id NOT IN (SELECT job_id FROM job_merges)`, fromS).Scan(&d.NewJobs); err != nil {
		return d, err
	}
	if d.Summary, err = st.WeeklySummary(ctx, fromS); err != nil {
		return d, err
	}
	rows, err := st.DB().QueryContext(ctx, `SELECT h.job_id, j.title, j.company, h.to_state, h.at
		FROM job_state_history h JOIN jobs j ON j.id = h.job_id WHERE h.at >= ? AND (`+store.StandingApplication+` OR `+store.StandingResponse+`) ORDER BY h.at, h.id`, fromS)
	if err != nil {
		return d, err
	}
	seenApplied, seenResp := map[int64]bool{}, map[string]bool{}
	for rows.Next() {
		var e DigestEvent
		if err := rows.Scan(&e.JobID, &e.Title, &e.Company, &e.State, &e.At); err != nil {
			rows.Close()
			return d, err
		}
		switch {
		case e.State == string(model.StateApplied):
			if !seenApplied[e.JobID] {
				seenApplied[e.JobID] = true
				d.Applied = append(d.Applied, e)
			}
		default:
			k := fmt.Sprintf("%d:%s", e.JobID, e.State)
			if !seenResp[k] {
				seenResp[k] = true
				d.Responses = append(d.Responses, e)
			}
		}
	}
	rows.Close()
	tracked, err := st.ListTracked(ctx)
	if err != nil {
		return d, err
	}
	g := tracker.Group(tracker.Items(tracked), now)
	horizon := now.Add(21 * 24 * time.Hour)
	for _, b := range [][]model.DeadlineItem{g.Today, g.Week, g.Later} {
		for _, it := range b {
			if at := tracker.ItemTime(it, now.Location()); !at.IsZero() && at.Before(horizon) {
				d.Upcoming = append(d.Upcoming, it)
			}
		}
	}
	return d, nil
}

// stateLabel is the digest wording of an application state in the UI language.
// A state without a message yields "": Has is the key-echo test (by
// TestMessagesParity every language carries the same key set, so "L(key) != key"
// and "Has(key)" agree), and the lookup itself runs once.
func stateLabel(state string) string {
	if state == "" {
		return ""
	}
	key := i18n.KeyState(state)
	if !i18n.Has(key) {
		return ""
	}
	return i18n.L(key)
}

func local(iso string) string {
	t := model.ParseTime(iso)
	if t.IsZero() {
		return ""
	}
	return i18n.ShortDate(i18n.Current(), t.In(Zone))
}

func localTime(it model.DeadlineItem) string {
	t := tracker.ItemTime(it, Zone)
	if t.IsZero() {
		return ""
	}
	return strings.TrimSuffix(i18n.ShortDate(i18n.Current(), t)+t.Format(" 15:04"), " 00:00") // midnight: no time was given
}

func (d Digest) period() string { return local(d.From) + " – " + local(d.To) }

var mdSpecial = regexp.MustCompile("[\\\\`*_\\[\\]<>#]")

// mdText writes text of a posting or a model as one line of plain Markdown.
func mdText(s string) string { return mdSpecial.ReplaceAllString(textnorm.Collapse(s), `\$0`) }

// Markdown renders the digest.
func (d Digest) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\n", i18n.L("digest.title"), d.period())
	fmt.Fprintf(&b, "## %s\n\n", i18n.L("digest.summary"))
	fmt.Fprintf(&b, i18n.L("digest.statsList"),
		d.NewJobs, d.Summary.Applied, d.Summary.Responses, d.Summary.Interviews, d.Summary.Offers, len(d.Upcoming))

	fmt.Fprintf(&b, "## %s\n\n", i18n.L("digest.top", d.Threshold))
	if len(d.TopMatches) == 0 {
		b.WriteString(i18n.L("digest.topEmpty") + "\n\n")
	}
	for i, m := range d.TopMatches {
		b.WriteString(i18n.L("digest.topLine", i+1, mdText(m.Company), mdText(m.Title), m.Score))
		if m.City != "" {
			fmt.Fprintf(&b, " — %s", mdText(m.City))
		}
		b.WriteString("\n")
		if m.Verdict != "" {
			fmt.Fprintf(&b, "   %s\n", mdText(m.Verdict))
		}
		if m.URL != "" {
			fmt.Fprintf(&b, "   %s\n", strings.NewReplacer("<", "%3C", ">", "%3E", "\n", "").Replace(m.URL))
		}
	}
	if len(d.TopMatches) > 0 {
		b.WriteString("\n")
	}

	b.WriteString("## " + i18n.L("digest.applied") + "\n\n")
	if len(d.Applied) == 0 {
		b.WriteString(i18n.L("digest.appliedEmpty") + "\n")
	}
	for _, e := range d.Applied {
		fmt.Fprintf(&b, "- %s · %s (%s)\n", mdText(e.Company), mdText(e.Title), local(e.At))
	}
	b.WriteString("\n## " + i18n.L("digest.responses") + "\n\n")
	if len(d.Responses) == 0 {
		b.WriteString(i18n.L("digest.responsesEmpty") + "\n")
	}
	for _, e := range d.Responses {
		fmt.Fprintf(&b, "- %s · %s: %s (%s)\n", mdText(e.Company), mdText(e.Title), stateLabel(e.State), local(e.At))
	}
	b.WriteString("\n## " + i18n.L("digest.upcoming") + "\n\n")
	if len(d.Upcoming) == 0 {
		b.WriteString(i18n.L("digest.upcomingEmpty") + "\n")
	}
	for _, it := range d.Upcoming {
		fmt.Fprintf(&b, "- %s — %s · %s (%s)\n", localTime(it), mdText(it.Label), mdText(it.Company+" / "+it.Title), stateLabel(string(it.State)))
	}
	return b.String()
}

// HTML renders the digest as one self-contained page (no scripts, no network).
func (d Digest) HTML() string {
	e := html.EscapeString
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="` + i18n.L("digest.htmlLang") + `"><head><meta charset="utf-8"><title>` + e(i18n.L("digest.title")) + `</title><style>
body{font:15px/1.5 -apple-system,Segoe UI,Helvetica,Arial,sans-serif;max-width:720px;margin:2rem auto;padding:0 1rem;color:#1c1c1e}
h1{font-size:1.5rem}h2{font-size:1.05rem;margin-top:1.8rem;border-bottom:1px solid #ddd;padding-bottom:.2rem}
.muted{color:#6b6b70}.score{font-weight:600}li{margin:.35rem 0}a{color:#2750d8}
.stats{display:flex;gap:1.5rem;flex-wrap:wrap}.stats div{min-width:5rem}.stats b{display:block;font-size:1.4rem}
</style></head><body>`)
	fmt.Fprintf(&b, "<h1>%s</h1><p class=\"muted\">%s</p>", e(i18n.L("digest.title")), e(d.period()))
	fmt.Fprintf(&b, `<div class="stats"><div><b>%d</b>%s</div><div><b>%d</b>%s</div><div><b>%d</b>%s</div><div><b>%d</b>%s</div></div>`,
		d.NewJobs, e(i18n.LN("digest.stat.newJobs", d.NewJobs)), d.Summary.Applied, e(i18n.LN("digest.stat.applied", d.Summary.Applied)),
		d.Summary.Responses, e(i18n.LN("digest.stat.responses", d.Summary.Responses)), len(d.Upcoming), e(i18n.LN("digest.stat.upcoming", len(d.Upcoming))))

	fmt.Fprintf(&b, "<h2>%s</h2>", e(i18n.L("digest.top", d.Threshold)))
	if len(d.TopMatches) == 0 {
		b.WriteString(`<p class="muted">` + e(i18n.L("digest.topEmpty")) + `</p>`)
	} else {
		b.WriteString("<ol>")
		for _, m := range d.TopMatches {
			title := e(m.Company + " · " + m.Title)
			if strings.HasPrefix(m.URL, "http://") || strings.HasPrefix(m.URL, "https://") {
				title = `<a href="` + e(m.URL) + `">` + title + `</a>`
			}
			fmt.Fprintf(&b, `<li><span class="score">%d</span> %s`, m.Score, title)
			if m.City != "" {
				fmt.Fprintf(&b, ` <span class="muted">— %s</span>`, e(m.City))
			}
			if m.Verdict != "" {
				fmt.Fprintf(&b, `<br><span class="muted">%s</span>`, e(m.Verdict))
			}
			b.WriteString("</li>")
		}
		b.WriteString("</ol>")
	}
	list := func(heading, empty string, n int, item func(i int) string) {
		fmt.Fprintf(&b, "<h2>%s</h2>", e(heading))
		if n == 0 {
			fmt.Fprintf(&b, `<p class="muted">%s</p>`, e(empty))
			return
		}
		b.WriteString("<ul>")
		for i := 0; i < n; i++ {
			b.WriteString("<li>" + item(i) + "</li>")
		}
		b.WriteString("</ul>")
	}
	list(i18n.L("digest.applied"), i18n.L("digest.appliedEmpty"), len(d.Applied), func(i int) string {
		x := d.Applied[i]
		return e(fmt.Sprintf("%s · %s (%s)", x.Company, x.Title, local(x.At)))
	})
	list(i18n.L("digest.responses"), i18n.L("digest.responsesEmpty"), len(d.Responses), func(i int) string {
		x := d.Responses[i]
		return e(fmt.Sprintf("%s · %s: %s (%s)", x.Company, x.Title, stateLabel(x.State), local(x.At)))
	})
	list(i18n.L("digest.upcoming"), i18n.L("digest.upcomingEmpty"), len(d.Upcoming), func(i int) string {
		x := d.Upcoming[i]
		return e(fmt.Sprintf("%s — %s · %s / %s", localTime(x), x.Label, x.Company, x.Title))
	})
	b.WriteString("</body></html>\n")
	return b.String()
}
