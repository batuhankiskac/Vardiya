package i18n

// Dynamic message-key formats.
//
// Several messages are looked up by a key built from a value ("state."+state,
// "match.role."+name, ...). The formats live here, next to the message tables
// they index, so a key format has one owner and call sites name their intent
// instead of re-typing the concatenation. The lookup contract is unchanged: an
// unknown key yields the key itself (key-echo), and Has reports whether the
// key exists in the Turkish (source) table — by TestMessagesParity every
// language carries the same key set, so "L(key) != key" and "Has(key)" agree.

// KeyState is the message key of an application state ("state.applied").
func KeyState(state string) string { return "state." + state }

// KeyEmployment is the message key of an employment type ("match.employment.full_time").
func KeyEmployment(value string) string { return "match.employment." + value }

// KeySeniority is the message key of a seniority level ("match.seniority.senior").
func KeySeniority(sen string) string { return "match.seniority." + sen }

// KeyRole is the message key of a role category ("match.role.engineering").
func KeyRole(name string) string { return "match.role." + name }

// KeyPresetName is the message key of a provider preset's display name.
func KeyPresetName(id string) string { return "preset." + id + ".name" }

// KeyPresetNote is the message key of a provider preset's note.
func KeyPresetNote(id string) string { return "preset." + id + ".note" }

// KeyPresetGroup is the message key of a preset group's label.
func KeyPresetGroup(id string) string { return "preset.group." + id }

// KeyProfileKind is the message key of a profile label kind ("profile.kind.school").
func KeyProfileKind(kind string) string { return "profile.kind." + kind }

// KeyProfileFact is the message key of the words around a profile fact.
func KeyProfileFact(key string) string { return "profile.fact." + key }

// KeyLangName is the message key of a language's display name ("apply.langName.en").
func KeyLangName(lang string) string { return "apply.langName." + lang }
