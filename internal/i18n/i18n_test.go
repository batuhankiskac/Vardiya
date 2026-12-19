package i18n

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"testing"
	"time"
)

var verb = regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z%]`)

func verbs(s string) []string { return verb.FindAllString(s, -1) }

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
