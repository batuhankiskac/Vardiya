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
	"sync/atomic"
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

// ShortDate formats "04.05.2026" (tr) / "4 May 2026" (en).
func ShortDate(lang string, t time.Time) string {
	if Normalize(lang) == EN {
		return t.Format("2 Jan 2006")
	}
	return t.Format("02.01.2006")
}

// current is the process-wide UI language for code that has no request
// context (engines, collectors, package-level sentinels). It is written at
// start-up (main.go) and whenever the user switches language
// (AppService.SetUIState); read it via Current. Services that already hold a
// store may keep using FromSettings, both agree because there is one writer path.
var current atomic.Value // string

// SetCurrent stores the process-wide UI language (normalised).
func SetCurrent(lang string) { current.Store(Normalize(lang)) }

// Current returns the process-wide UI language, Default before SetCurrent.
func Current() string {
	if v, ok := current.Load().(string); ok {
		return v
	}
	return Default
}

// Has reports whether key exists in the Turkish (source) table.
func Has(key string) bool { _, ok := messages[TR][key]; return ok }

// L is T in the current process-wide language.
func L(key string, args ...any) string { return T(Current(), key, args...) }

// LN is TN in the current process-wide language.
func LN(key string, n int, args ...any) string { return TN(Current(), key, n, args...) }

// Error is an error whose text is resolved when Error() is called, not when
// it is created, so package-level sentinels (var ErrX = i18n.NewError(..))
// still follow a later language switch. Identity comparison (errors.Is against
// the sentinel pointer) keeps working because NewError returns a pointer.
type Error struct {
	Key  string
	Args []any
}

// NewError builds a lazily localised error for key.
func NewError(key string, args ...any) *Error { return &Error{Key: key, Args: args} }

// Errorf is NewError returning the error interface (call-site shorthand).
func Errorf(key string, args ...any) error { return NewError(key, args...) }

func (e *Error) Error() string { return L(e.Key, e.Args...) }

// register merges per-area message tables into messages. Area files call it
// from init() so messages.go does not grow into one unreadable block.
func register(tr, en map[string]string) {
	for k, v := range tr {
		messages[TR][k] = v
	}
	for k, v := range en {
		messages[EN][k] = v
	}
}
