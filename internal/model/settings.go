package model

// Settings-table keys and key prefixes shared by several packages.
//
// They live in the bottom package (model imports nothing internal) so that
// every writer and reader of the settings table agrees on one spelling
// without importing each other, the same way the sentinel errors in
// errors.go do. Domain packages alias these constants for their existing
// callers; they never redefine the literal itself.
//
// The values are persisted in existing databases and some are mirrored by
// the frontend: never rename a key, only append new ones.

// SettingProfileVersion is the settings key holding the current profile
// match-version (profile.MatchVersion). Rows whose match_profile differs are
// reported as stale.
const SettingProfileVersion = "profile.version"

// SettingRoutingPrefix prefixes the settings key of a task-class route;
// SettingRoutingKey builds the full key ("routing."+class).
const SettingRoutingPrefix = "routing."

// SettingRoutingKey is the settings key of the route of one task class.
func SettingRoutingKey(class string) string { return SettingRoutingPrefix + class }

// SettingUIPrefix prefixes the UI-preference keys the frontend reads and
// writes through the app service's UI-state methods.
const SettingUIPrefix = "ui."

// SettingUIWindow is the settings key of the remembered window geometry.
// It is written only by the Go side (winstate); the UI-state writer refuses
// it so the frontend cannot overwrite the geometry.
const SettingUIWindow = "ui.window"

// SettingTypstPath is the settings key of the custom typst binary path
// ("" = detect one).
const SettingTypstPath = "typst.path"

// KeyEmailIMAPPrefix prefixes the keychain ids of the mailbox password and
// the provider ids an imported backup may carry that name under (the key
// store also holds the mailbox password, and a provider of an imported
// backup may carry its name). SQL and Windows key names do not tell
// capitals apart, so comparisons lowercase first.
const KeyEmailIMAPPrefix = "email-imap-"

// Prefixes of the keys in the notified table whose notice stays due for a long
// time: store.MarkNotified never drops these records, or the notice would be
// shown again.
const (
	NoticeFollowUpPrefix    = "followup:"     // built by tracker, read back by remind
	NoticeProgramOpenPrefix = "program:open:" // built by programs
	NoticeProgramLeadPrefix = "program:lead:"
)
