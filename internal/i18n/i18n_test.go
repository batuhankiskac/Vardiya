package i18n

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

var verb = regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z%]`)

// verbs lists the fmt verbs of s in order; a literal "%%" is not an argument
// (English puts the percent sign after the number, Turkish before it).
func verbs(s string) []string {
	var out []string
	for _, v := range verb.FindAllString(s, -1) {
		if v != "%%" {
			out = append(out, v)
		}
	}
	return out
}

// Every language has exactly the Turkish keys, with the same fmt verbs in order.
func TestMessagesParity(t *testing.T) {
	for lang, m := range messages {
		if lang == TR {
			continue
		}
		for k, trMsg := range messages[TR] {
			msg, ok := m[k]
			if !ok {
				t.Errorf("%s: missing key %q", lang, k)
				continue
			}
			a, b := verbs(trMsg), verbs(msg)
			if len(a) != len(b) {
				t.Errorf("%s %q: verbs %v, Turkish has %v", lang, k, b, a)
				continue
			}
			for i := range a {
				if a[i] != b[i] {
					t.Errorf("%s %q: verb %d is %s, Turkish has %s", lang, k, i, b[i], a[i])
				}
			}
		}
		var extra []string
		for k := range m {
			if _, ok := messages[TR][k]; !ok {
				extra = append(extra, k)
			}
		}
		sort.Strings(extra)
		if len(extra) > 0 {
			t.Errorf("%s: keys not in Turkish: %v", lang, extra)
		}
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{"": TR, "tr": TR, "TR-tr": TR, "en": EN, "en-GB": EN, " EN ": EN, "de": TR} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTAndTN(t *testing.T) {
	if got := T(EN, "tray.open"); got != "Open Vardiya" {
		t.Errorf("T en = %q", got)
	}
	if got := T("xx", "tray.open"); got != "Vardiya'yı aç" {
		t.Errorf("unknown lang should fall back to Turkish, got %q", got)
	}
	if got := T(EN, "no.such.key"); got != "no.such.key" {
		t.Errorf("unknown key = %q", got)
	}
	if got := TN(EN, "tray.today", 1, 1); got != "Today: 1 reminder" {
		t.Errorf("TN one = %q", got)
	}
	if got := TN(EN, "tray.today", 3, 3); got != "Today: 3 reminders" {
		t.Errorf("TN other = %q", got)
	}
	if got := TN(TR, "tray.today", 0, 0); got != "Bugün: 0 hatırlatma" {
		t.Errorf("TN tr = %q", got)
	}
}

type getter struct {
	v   string
	err error
}

func (g getter) GetSetting(context.Context, string) (string, error) { return g.v, g.err }

func TestFromSettings(t *testing.T) {
	ctx := context.Background()
	if got := FromSettings(ctx, getter{v: "en"}); got != EN {
		t.Errorf("en: %q", got)
	}
	if got := FromSettings(ctx, getter{err: errors.New("missing")}); got != Default {
		t.Errorf("error: %q", got)
	}
	if got := FromSettings(ctx, nil); got != Default {
		t.Errorf("nil: %q", got)
	}
}

func TestShortDateTime(t *testing.T) {
	d := time.Date(2026, 12, 2, 9, 5, 0, 0, time.UTC)
	if got := ShortDateTime(TR, d); got != "2 Ara 09:05" {
		t.Errorf("tr: %q", got)
	}
	if got := ShortDateTime(EN, d); got != "2 Dec 09:05" {
		t.Errorf("en: %q", got)
	}
}

// English text must not contain Turkish letters (a missing translation that
// was copied from Turkish). Brand names stay ASCII-safe: none of the English
// messages needs a Turkish diacritic.
func TestEnglishHasNoTurkishLetters(t *testing.T) {
	for k, v := range messages[EN] {
		if strings.ContainsAny(v, "çğıöşüÇĞİÖŞÜ") {
			t.Errorf("en %q contains Turkish letters: %q", k, v)
		}
	}
}

// Every message key used through the Go call sites resolves in both languages
// (a key typo would silently render the key itself).
func TestNewKeysResolve(t *testing.T) {
	cases := []struct{ key, tr, en string }{
		{"autopilot.note.fillProfile", "önce profilini doldur", "fill in your profile first"},
		{"busy.fetch", "kaynak çekimi sürüyor", "a source fetch is running"},
		{"match.filter.noDeadline", "son başvuru tarihi yok", "no application deadline"},
		{"quality.noLink", "İlanın açılabilir bir başvuru bağlantısı yok.", "The posting has no usable application link."},
		{"preset.cli_codex.name", "OpenAI Codex (ChatGPT aboneliği)", "OpenAI Codex (ChatGPT subscription)"},
	}
	for _, c := range cases {
		if got := T(TR, c.key); got != c.tr {
			t.Errorf("tr %q = %q", c.key, got)
		}
		if got := T(EN, c.key); got != c.en {
			t.Errorf("en %q = %q", c.key, got)
		}
	}
}

func TestCurrentLanguageAndLazyError(t *testing.T) {
	t.Cleanup(func() { SetCurrent(TR) })
	err := NewError("autopilot.err.disabled") // created before the switch
	SetCurrent("en-GB")
	if Current() != EN || err.Error() != "autopilot is off" {
		t.Errorf("current=%q err=%q", Current(), err.Error())
	}
	if got := LN("match.summary.total", 3, 3); got != "3 jobs processed" {
		t.Errorf("L = %q", got)
	}
	SetCurrent("tr")
	if err.Error() != "otomatik pilot kapalı" {
		t.Errorf("after switching back: %q", err.Error())
	}
	if got := LN("quality.dup", 1); got != "Aynı ilan başka bir kaynakta da var." {
		t.Errorf("LN = %q", got)
	}
}
