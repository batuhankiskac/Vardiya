package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// KariyerKapisi reads Kariyer Kapısı (kariyerkapisi.gov.tr), the Presidency's
// public-sector recruitment portal where ministries, universities, state
// companies and other public bodies publish their staff calls (sözleşmeli
// personel, memur, ÖSYM merkezi yerleştirme ...) for every profession.
//
// The public "İşe Alım" page needs no login: its own script loads the whole
// active listing (about 50 calls) from the portal API with one unauthenticated
// POST (/ilan/GetIseAlimPage) and the per-posting text from
// /ilan/GetIlanPreviewPublic. Those are the requests a browser makes when the
// page opens; the portal also publishes the same listing as an official RSS
// feed (kariyerkapisi.gov.tr/RSS, "Güncel ilanları sitene ekle"), but the RSS
// lacks the application deadline, so the JSON is read instead. robots.txt is
// absent (404) on both hosts.
//
// Two kinds of posting exist: ilanTipi 1 is applied for on the portal
// (e-Devlet login, the detail carries the call text); ilanTipi 2 only links to
// an external application site (often ÖSYM) and has no text, so it needs no
// detail request. Detail requests are made only for new type-1 postings,
// capped per run like the other Turkish platforms.
type KariyerKapisi struct {
	APIURL      string // e.g. https://api.kariyerkapisi.gov.tr/api
	SiteURL     string // origin used for canonical job URLs
	DetailLimit int
}

func (s *KariyerKapisi) ATS() model.ATS { return model.ATSKariyerKapisi }

const (
	kkListPath    = "/ilan/GetIseAlimPage"
	kkSearchPath  = "/ilan/SearchIlanPublic"
	kkDetailPath  = "/ilan/GetIlanPreviewPublic"
	kkTypeOnSite  = 1 // apply on the portal (has call text)
	kkTypeLinkOut = 2 // apply on an external site (no call text)
)

type kkIlan struct {
	GUID         string `json:"guid"`
	KurumAdi     string `json:"kurumAdi"`
	BirimAdi     string `json:"birimAdi"`
	IlanBaslik   string `json:"ilanBaslik"`
	IlanTipi     int    `json:"ilanTipi"`
	IlanTuru     string `json:"ilanTuru"`
	BasTarih     string `json:"basTarih"`
	BitTarih     string `json:"bitTarih"`
	BasvuruLinki string `json:"basvuruLinki"`
}

type kkSearchBody struct {
	KurumID    int    `json:"krM_ID"`
	SearchText string `json:"searchText"`
	Il         string `json:"il"`
	IlanTuru   string `json:"ilanTuru"`
}

func (s *KariyerKapisi) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	api := strings.TrimRight(contract.FirstNonEmpty(s.APIURL, "https://api.kariyerkapisi.gov.tr/api"), "/")
	site := strings.TrimRight(contract.FirstNonEmpty(s.SiteURL, "https://kariyerkapisi.gov.tr"), "/")
	limit := s.DetailLimit
	if limit <= 0 {
		limit = 15
	}
	// No queries (the default): the complete active listing in one request.
	// User-configured queries use the portal's public text search instead.
	var all []kkIlan
	if len(req.Company.Queries) == 0 {
		var page struct {
			SearchIlan *[]kkIlan `json:"searchIlan"`
		}
		if err := kkPost(ctx, c, api+kkListPath, kkSearchBody{Il: "0", IlanTuru: "0"}, &page); err != nil {
			return Result{}, err
		}
		if page.SearchIlan == nil {
			// A changed API shape must fail loudly, not look like "no calls".
			return Result{}, i18n.NewError("sources.kariyerkapisi.noList")
		}
		all = *page.SearchIlan
	} else {
		for _, q := range req.Company.Queries {
			q = strings.TrimSpace(q)
			if q == "" {
				continue
			}
			var list []kkIlan
			if err := kkPost(ctx, c, api+kkSearchPath, kkSearchBody{SearchText: q, Il: "0", IlanTuru: "0"}, &list); err != nil {
				return Result{}, err
			}
			all = append(all, list...)
		}
	}
	var res Result
	seen := map[string]bool{}
	var fresh, retry []int
	summaries := map[int]string{}
	for _, it := range all {
		id := strings.TrimSpace(it.GUID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		detail := site + "/IlanDetay?i=" + url.QueryEscape(id)
		apply := detail
		if it.IlanTipi == kkTypeLinkOut {
			if u := strings.TrimSpace(it.BasvuruLinki); strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
				apply = u
			}
		}
		kurum := strings.TrimSpace(it.KurumAdi)
		turu := strings.TrimRight(strings.TrimSpace(it.IlanTuru), ", ")
		rj := RawJob{
			SourceID:        id,
			URL:             detail,
			ApplyURL:        apply,
			Title:           kkTitle(it.IlanBaslik, kurum),
			Department:      strings.TrimSpace(it.BirimAdi),
			Company:         kurum,
			CountryHint:     "TR",
			EmploymentHint:  turkishEmploymentHint(turu),
			FilterText:      turu,
			DescriptionHTML: kkSummaryHTML(it, turu),
			PostedAt:        kkTime(it.BasTarih),
			DeadlineAt:      kkDeadline(it.BitTarih),
		}
		if rj.Title == "" {
			continue
		}
		if it.IlanTipi != kkTypeLinkOut && req.Known[id] {
			// An empty description keeps the stored call text; the summary
			// alone would overwrite it.
			summaries[len(res.Jobs)], rj.DescriptionHTML = rj.DescriptionHTML, ""
			if req.Thin[id] && MatchKeywords(req.Company.Keywords, rj.Title, rj.Department, turu) {
				retry = append(retry, len(res.Jobs))
			}
		} else if it.IlanTipi != kkTypeLinkOut && MatchKeywords(req.Company.Keywords, rj.Title, rj.Department, turu) {
			if len(fresh) >= limit {
				// Leave beyond-cap new postings unknown until a later run:
				// storing them without their text would make them Known and
				// starve them of a detail forever.
				continue
			}
			fresh = append(fresh, len(res.Jobs))
		}
		res.Jobs = append(res.Jobs, rj)
	}
	for _, i := range withRetries(fresh, retry, limit) {
		var d struct {
			IlanMetni string `json:"ilanMetni"`
		}
		if err := kkPost(ctx, c, api+kkDetailPath, map[string]string{"ilanGuid": res.Jobs[i].SourceID}, &d); err != nil {
			continue // a failed detail must not discard the listing row
		}
		if body := bbcodeToHTML(d.IlanMetni); body != "" {
			res.Jobs[i].DescriptionHTML += summaries[i] + body
		}
	}
	return res, nil
}

// kkPost sends one JSON POST to the portal API and decodes the answer. An
// empty body (the API answers 204 for an unknown posting) is a decode error.
func kkPost(ctx context.Context, c Doer, rawURL string, body any, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	_, _, _, err = getJSON(ctx, c, "POST", rawURL, bytes.NewReader(b), nil, out)
	return err
}

// kkTitle drops the "KURUM ADI - " prefix the portal repeats in front of most
// titles (sometimes twice); the employer is stored separately.
func kkTitle(title, kurum string) string {
	t := strings.Join(strings.Fields(title), " ")
	k := strings.Join(strings.Fields(kurum), " ")
	for k != "" && strings.HasPrefix(t, k+" - ") && len(t) > len(k)+3 {
		t = strings.TrimSpace(t[len(k)+3:])
	}
	return t
}

// kkTime parses the portal's zone-less local timestamps ("2026-12-20T23:59:00")
// as Turkey time.
func kkTime(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, trt); err == nil {
			return model.FormatTime(t)
		}
	}
	return timeFrom(s)
}

// kkSummaryHTML is the listing facts as a short block, so a posting without
// call text (external application, or detail not fetched yet) still says what
// it is. Only portal data is used.
func kkSummaryHTML(it kkIlan, turu string) string {
	var b strings.Builder
	line := func(label, v string) {
		if v = strings.TrimSpace(v); v != "" {
			b.WriteString("<p><b>" + label + ":</b> " + htmlEscape(v) + "</p>")
		}
	}
	line("Kurum", it.KurumAdi)
	line("Birim", it.BirimAdi)
	line("İlan türü", turu)
	// The text of a call is stored once: a deadline in it would stay when it is
	// extended. The job has a field for it.
	if t, err := time.ParseInLocation("2006-01-02T15:04:05", strings.TrimSpace(it.BitTarih), trt); err == nil && it.IlanTipi == kkTypeLinkOut {
		layout := "02.01.2006 15:04"
		if len(wholeDay(it.BitTarih)) == 10 {
			layout = "02.01.2006" // midnight means the whole day, see kkDeadline
		}
		line("Son başvuru", t.Format(layout))
	}
	if it.IlanTipi == kkTypeLinkOut {
		line("Başvuru", strings.TrimSpace(it.BasvuruLinki))
	}
	return b.String()
}

var (
	reBBTag = regexp.MustCompile(`(?i)\[(/?)(b|i|u|s|justify|center|left|right|size|color|font|url|table|tr|td|th|list|ul|ol|li|\*|sub|sup|quote|img|hr|indent)(=[^\]]*)?\]`)
	// The end of a table cell, of a row or list item, and the start of a [*]
	// item part words that would run together without their tags.
	reBBCell = regexp.MustCompile(`(?i)\[/t[dh]\]`)
	reBBRow  = regexp.MustCompile(`(?i)\[/(tr|li)\][ \t]*\n?|\n?\[\*\]`)
	reBlank  = regexp.MustCompile(`(<br>\s*){3,}`)
)

// bbcodeToHTML renders the BBCode-like call text of the portal as plain
// paragraphs: text is escaped first, bold/italic/underline survive, every
// other known tag is dropped, table rows and list items get their own line and
// newlines become <br>. The collector sanitizes
// the result again.
func bbcodeToHTML(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	if s == "" {
		return ""
	}
	s = htmlEscape(s)
	s = reBBRow.ReplaceAllString(reBBCell.ReplaceAllString(s, " "), "\n")
	s = reBBTag.ReplaceAllStringFunc(s, func(m string) string {
		sub := reBBTag.FindStringSubmatch(m)
		switch strings.ToLower(sub[2]) {
		case "b", "i", "u":
			return "<" + sub[1] + strings.ToLower(sub[2]) + ">"
		}
		return ""
	})
	s = strings.ReplaceAll(s, "\n", "<br>")
	s = reBlank.ReplaceAllString(s, "<br><br>")
	return "<div>" + s + "</div>"
}
