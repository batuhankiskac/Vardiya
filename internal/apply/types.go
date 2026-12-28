// Package apply builds an application package for one job from the master
// profile: which facts go on the one-page CV, how they are worded for this
// job, a cover letter, answers to common form questions, the keyword gaps and
// the ATS readability check.
//
// Invariants:
//   - Every generated sentence traces to profile fact IDs. The model only
//     selects IDs, rephrases the selected facts and cites IDs; code drops
//     unknown IDs and runs the fabrication validator (validate.go) over all
//     text. Flags are shown to the user, never silently dropped.
//   - User edits always win: generated text is stored next to the user's
//     version (Bullet.Generated vs Bullet.Text) and regeneration is an
//     explicit per-section action.
//   - Nothing here submits anything anywhere.
package apply

import (
	"crypto/sha256"
	"encoding/hex"
)

// Application statuses.
const (
	StatusDraft   = "draft"
	StatusReady   = "ready"
	StatusApplied = "applied"
)

// ValidStatus reports whether s is a known status.
func ValidStatus(s string) bool {
	return s == StatusDraft || s == StatusReady || s == StatusApplied
}

// Selection is the model's choice of what goes on the CV, after code
// validated the IDs.
type Selection struct {
	FactIDs   []string `json:"factIds"`   // experience/project bullets (or bare items) and certifications, most relevant first
	Skills    []string `json:"skills"`    // skill IDs to list first
	Rationale string   `json:"rationale"` // one Turkish sentence
	Dropped   []string `json:"dropped"`   // IDs the model returned that were invalid or over the caps
	Edited    bool     `json:"edited"`    // the user added, removed or reordered bullets since the generation
}

// Entailment is the cached verdict of the optional LLM faithfulness check.
type Entailment struct {
	Hash    string `json:"hash"`    // of the bullet text it judged; stale when the text changes
	Verdict string `json:"verdict"` // supported | partial | unsupported
	Reason  string `json:"reason"`
}

// Bullet is one CV line. Text is what the CV shows and always wins; Generated
// is what the model wrote (empty when the master text is used as is).
type Bullet struct {
	FactID    string      `json:"factId"`
	Text      string      `json:"text"`
	Generated string      `json:"generated"`
	Edited    bool        `json:"edited"`
	Entail    *Entailment `json:"entail"`
}

// Letter is the cover letter. FactIDs are the facts it cites.
type Letter struct {
	Text    string   `json:"text"`
	FactIDs []string `json:"factIds"`
	Edited  bool     `json:"edited"`
	Note    string   `json:"note"` // the user's motivation note
	// WrittenFrom is the note the text was written from, when the user changed it since.
	WrittenFrom string `json:"writtenFrom,omitempty"`
	NoteChanged bool   `json:"noteChanged,omitempty"` // WrittenFrom counts, also when it is empty
	// ProfileVersion is the profile it was written from; "" = that of the package.
	ProfileVersion string `json:"profileVersion"`
}

// setNote changes the note. The text still rests on the one before.
func (l *Letter) setNote(note string) {
	if !l.NoteChanged && l.WrittenFrom == "" && note != l.Note {
		l.WrittenFrom, l.NoteChanged = l.Note, true
	}
	l.Note = note
}

// Answer sources.
const (
	SourceBank      = "bank"      // the user's answer bank, verbatim
	SourceProfile   = "profile"   // composed from the profile preferences
	SourceGenerated = "generated" // written by the model from cited facts
	SourceUser      = "user"      // typed or edited by the user
	SourceEmpty     = "empty"     // left for the user
)

// AnswerItem is one form question with its answer.
type AnswerItem struct {
	Key      string `json:"key"`
	Question string `json:"question"`
	Text     string `json:"text"`
	Source   string `json:"source"`
	BankID   string `json:"bankId"`
	// Open: it is empty because the bank and the profile had nothing, not because the user
	// emptied it. It is filled when they have.
	Open    bool     `json:"open,omitempty"`
	FactIDs []string `json:"factIds"`
	Note    string   `json:"note"`
}

// Application is one stored package (one per job).
type Application struct {
	ID             int64        `json:"id"`
	JobID          int64        `json:"jobId"`
	Status         string       `json:"status"`
	Lang           string       `json:"lang"`     // en | tr
	Template       string       `json:"template"` // classic | modern (see typst.NormTemplate)
	Selection      Selection    `json:"selection"`
	Bullets        []Bullet     `json:"bullets"`
	Letter         Letter       `json:"letter"`
	Answers        []AnswerItem `json:"answers"`
	ProfileVersion string       `json:"profileVersion"`
	ProfileVariant string       `json:"profileVariant"`
	PDFPath        string       `json:"pdfPath"`
	CreatedAt      string       `json:"createdAt"`
	UpdatedAt      string       `json:"updatedAt"`
	PostingChanged int          `json:"postingChanged"` // the parts older than the posting's text, see partCV
}

// Parts of a package in Application.PostingChanged.
const (
	partCV = 1 << iota
	partLetter
	partAnswers
)

// TextHash identifies a text for cache-style comparisons.
func TextHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:6])
}
