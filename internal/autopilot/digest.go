package autopilot

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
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
	if err = st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE first_seen_at >= ?`, fromS).Scan(&d.NewJobs); err != nil {
		return d, err
	}
	if d.Summary, err = st.WeeklySummary(ctx, fromS); err != nil {
		return d, err
	}
	rows, err := st.DB().QueryContext(ctx, `SELECT h.job_id, j.title, j.company, h.from_state, h.to_state, h.at
		FROM job_state_history h JOIN jobs j ON j.id = h.job_id WHERE h.at >= ? ORDER BY h.at, h.id`, fromS)
	if err != nil {
		return d, err
	}
	seenApplied, seenResp := map[int64]bool{}, map[string]bool{}
	for rows.Next() {
		var e DigestEvent
		var from string
		if err := rows.Scan(&e.JobID, &e.Title, &e.Company, &from, &e.State, &e.At); err != nil {
			rows.Close()
			return d, err
		}
		switch {
		case e.State == "applied" && !seenApplied[e.JobID]:
			seenApplied[e.JobID] = true
			d.Applied = append(d.Applied, e)
		case (e.State == "interview" || e.State == "offer" || e.State == "rejected") && (from == "applied" || from == "interview"):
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
			if at := model.ParseTime(it.At); !at.IsZero() && at.Before(horizon) {
				d.Upcoming = append(d.Upcoming, it)
			}
		}
	}
	return d, nil
}

var stateTR = map[string]string{
	"applied": "başvuruldu", "interview": "mülakat", "offer": "teklif", "rejected": "olumsuz",
	"saved": "kaydedildi", "preparing": "hazırlanıyor", "new": "yeni",
}

func local(iso string) string {
	t := model.ParseTime(iso)
	if t.IsZero() {
		return ""
	}
	return t.In(Istanbul).Format("02.01.2006")
}

func localTime(iso string) string {
	t := model.ParseTime(iso)
	if t.IsZero() {
		return ""
	}
	return t.In(Istanbul).Format("02.01.2006 15:04")
}

func (d Digest) period() string { return local(d.From) + " – " + local(d.To) }

// Markdown renders the digest.
func (d Digest) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Vardiya haftalık özet\n\n%s\n\n", d.period())
	b.WriteString("## Özet\n\n")
	fmt.Fprintf(&b, "- Yeni ilan: %d\n- Gönderilen başvuru: %d\n- Yanıt: %d (mülakat %d, teklif %d)\n- Yaklaşan tarih: %d\n\n",
		d.NewJobs, d.Summary.Applied, d.Summary.Responses, d.Summary.Interviews, d.Summary.Offers, len(d.Upcoming))

	fmt.Fprintf(&b, "## En uygun ilanlar (puan %d ve üzeri)\n\n", d.Threshold)
	if len(d.TopMatches) == 0 {
		b.WriteString("Bu hafta eşiği geçen yeni ilan yok.\n\n")
	}
	for i, m := range d.TopMatches {
		fmt.Fprintf(&b, "%d. **%s · %s** — %d puan", i+1, m.Company, m.Title, m.Score)
		if m.City != "" {
			fmt.Fprintf(&b, " — %s", m.City)
		}
		b.WriteString("\n")
		if m.Verdict != "" {
			fmt.Fprintf(&b, "   %s\n", m.Verdict)
		}
		if m.URL != "" {
			fmt.Fprintf(&b, "   %s\n", m.URL)
		}
	}
	if len(d.TopMatches) > 0 {
		b.WriteString("\n")
	}

	b.WriteString("## Gönderilen başvurular\n\n")
	if len(d.Applied) == 0 {
		b.WriteString("Bu hafta başvuru gönderilmedi.\n")
	}
	for _, e := range d.Applied {
		fmt.Fprintf(&b, "- %s · %s (%s)\n", e.Company, e.Title, local(e.At))
	}
	b.WriteString("\n## Yanıtlar\n\n")
	if len(d.Responses) == 0 {
		b.WriteString("Bu hafta yanıt gelmedi.\n")
	}
	for _, e := range d.Responses {
		fmt.Fprintf(&b, "- %s · %s: %s (%s)\n", e.Company, e.Title, stateTR[e.State], local(e.At))
	}
	b.WriteString("\n## Yaklaşan son tarihler ve adımlar\n\n")
	if len(d.Upcoming) == 0 {
		b.WriteString("Önümüzdeki üç haftada kayıtlı tarih yok.\n")
	}
	for _, it := range d.Upcoming {
		fmt.Fprintf(&b, "- %s — %s · %s (%s)\n", localTime(it.At), it.Label, it.Company+" / "+it.Title, stateTR[string(it.State)])
	}
	return b.String()
}

// HTML renders the digest as one self-contained page (no scripts, no network).
func (d Digest) HTML() string {
	e := html.EscapeString
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="tr"><head><meta charset="utf-8"><title>Vardiya haftalık özet</title><style>
body{font:15px/1.5 -apple-system,Segoe UI,Helvetica,Arial,sans-serif;max-width:720px;margin:2rem auto;padding:0 1rem;color:#1c1c1e}
h1{font-size:1.5rem}h2{font-size:1.05rem;margin-top:1.8rem;border-bottom:1px solid #ddd;padding-bottom:.2rem}
.muted{color:#6b6b70}.score{font-weight:600}li{margin:.35rem 0}a{color:#2750d8}
.stats{display:flex;gap:1.5rem;flex-wrap:wrap}.stats div{min-width:5rem}.stats b{display:block;font-size:1.4rem}
</style></head><body>`)
	fmt.Fprintf(&b, "<h1>Vardiya haftalık özet</h1><p class=\"muted\">%s</p>", e(d.period()))
	fmt.Fprintf(&b, `<div class="stats"><div><b>%d</b>yeni ilan</div><div><b>%d</b>başvuru</div><div><b>%d</b>yanıt</div><div><b>%d</b>yaklaşan tarih</div></div>`,
		d.NewJobs, d.Summary.Applied, d.Summary.Responses, len(d.Upcoming))

	fmt.Fprintf(&b, "<h2>En uygun ilanlar (puan %d ve üzeri)</h2>", d.Threshold)
	if len(d.TopMatches) == 0 {
		b.WriteString(`<p class="muted">Bu hafta eşiği geçen yeni ilan yok.</p>`)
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
	list("Gönderilen başvurular", "Bu hafta başvuru gönderilmedi.", len(d.Applied), func(i int) string {
		x := d.Applied[i]
		return e(fmt.Sprintf("%s · %s (%s)", x.Company, x.Title, local(x.At)))
	})
	list("Yanıtlar", "Bu hafta yanıt gelmedi.", len(d.Responses), func(i int) string {
		x := d.Responses[i]
		return e(fmt.Sprintf("%s · %s: %s (%s)", x.Company, x.Title, stateTR[x.State], local(x.At)))
	})
	list("Yaklaşan son tarihler ve adımlar", "Önümüzdeki üç haftada kayıtlı tarih yok.", len(d.Upcoming), func(i int) string {
		x := d.Upcoming[i]
		return e(fmt.Sprintf("%s — %s · %s / %s", localTime(x.At), x.Label, x.Company, x.Title))
	})
	b.WriteString("</body></html>\n")
	return b.String()
}
