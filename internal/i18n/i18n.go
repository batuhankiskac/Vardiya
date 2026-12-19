// Package i18n localises the few user-visible strings Go produces itself:
// the tray menu, desktop notifications (reminders) and messages the UI shows
// verbatim. The UI language lives in the settings table under SettingKey
// ("ui.language", values "tr"/"en"); the frontend writes it, Go reads it.
//
// Invariants:
//   - Turkish is the default and the fallback: an unknown language, a missing
//     setting or a key missing in English all yield the Turkish text, and an
//     unknown key yields the key itself (never an empty string).
//   - Messages are fmt format strings; every language uses the same verbs in
//     the same order for a key (checked by TestMessagesParity).
//   - LLM prompts and generated documents (CV, cover letter) do NOT use this
//     package: they follow the job posting's language.
package i18n

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Supported languages.
const (
	TR = "tr"
	EN = "en"
	// Default is used when nothing (valid) is stored.
	Default = TR
	// SettingKey is the settings-table key holding the UI language. The
	// frontend (src/i18n/index.ts SETTING_KEY) writes the same key.
	SettingKey = "ui.language"
)

// Normalize maps any input to a supported language ("en-GB" -> "en", "" -> "tr").
func Normalize(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	if strings.HasPrefix(l, EN) {
		return EN
	}
	return TR
}

// Valid reports whether lang is exactly a supported language code.
func Valid(lang string) bool { return lang == TR || lang == EN }

// SettingGetter is the part of the store needed to read the language.
type SettingGetter interface {
	GetSetting(ctx context.Context, key string) (string, error)
}

// FromSettings returns the stored UI language, Default when unset or unreadable.
func FromSettings(ctx context.Context, s SettingGetter) string {
	if s == nil {
		return Default
	}
	v, err := s.GetSetting(ctx, SettingKey)
	if err != nil {
		return Default
	}
	return Normalize(v)
}

func lookup(lang, key string) string {
	if m, ok := messages[Normalize(lang)]; ok {
		if s, ok := m[key]; ok {
			return s
		}
	}
	if s, ok := messages[TR][key]; ok {
		return s
	}
	return key
}

// T returns the message for key in lang, formatted with args (fmt verbs).
func T(lang, key string, args ...any) string {
	msg := lookup(lang, key)
	if len(args) == 0 {
		return msg
	}
	return fmt.Sprintf(msg, args...)
}

// TN is T for count-dependent messages: it uses key+".one" when n == 1 and
// key+".other" otherwise. n is not passed implicitly; include it in args.
func TN(lang, key string, n int, args ...any) string {
	form := ".other"
	if n == 1 {
		form = ".one"
	}
	return T(lang, key+form, args...)
}

var monthsTR = [...]string{"Oca", "Şub", "Mar", "Nis", "May", "Haz", "Tem", "Ağu", "Eyl", "Eki", "Kas", "Ara"}

// ShortDateTime formats "2 Ara 15:04" (tr) / "2 Dec 15:04" (en), 24-hour.
func ShortDateTime(lang string, t time.Time) string {
	if Normalize(lang) == EN {
		return t.Format("2 Jan 15:04")
	}
	return fmt.Sprintf("%d %s %s", t.Day(), monthsTR[t.Month()-1], t.Format("15:04"))
}
