package autopilot

import (
	"sort"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Funnel stages stored in autopilot_jobs.stage.
const (
	StageNew        = "new"        // discovered, not yet filtered
	StageCandidate  = "candidate"  // passed the cheap local filters, waits for extraction
	StageExtracting = "extracting" // in the extraction queue
	StageReady      = "ready"      // extracted; waits for the rerank budget
	StageRanked     = "ranked"     // LLM score stored on the job
	StageSkipped    = "skipped"    // dropped by a filter (reason says which)
)

// profileTerms are the stemmed terms the keyword prefilter looks for: skills
// (with aliases and technologies) and target roles. Empty when the profile
// names neither, in which case the prefilter lets everything through.
func profileTerms(p *profile.Profile) map[string]bool {
	terms := map[string]bool{}
	for _, t := range match.Tokens(strings.Join(profile.SkillTerms(p), " ")) {
		terms[t] = true
	}
	for _, t := range match.Tokens(strings.Join(p.Preferences.TargetRoles, " ")) {
		terms[t] = true
	}
	return terms
}

// KeywordScore is the free local prefilter: how many profile terms occur in
// the posting, with title hits weighing triple. It returns a 0-1 score and
// whether the job is plausible (a title hit, or two distinct hits anywhere; one
// when the profile has a single term).
// A job's extracted skills count as text once they exist.
func KeywordScore(terms map[string]bool, j model.Job) (score float64, plausible bool) {
	if len(terms) == 0 {
		return 0.5, true
	}
	title := map[string]bool{}
	for _, t := range match.Tokens(j.Title) {
		title[t] = true
	}
	body := map[string]bool{}
	text := j.DescriptionText
	if len(text) > 4000 {
		text = text[:4000]
	}
	for _, t := range match.Tokens(text + " " + strings.Join(j.SkillsRequired, " ") + " " + strings.Join(j.SkillsNice, " ")) {
		body[t] = true
	}
	titleHits, hits := 0, 0
	for t := range terms {
		if title[t] {
			titleHits++
		}
		if title[t] || body[t] {
			hits++
		}
	}
	score = min(1, float64(hits+2*titleHits)/8)
	return score, titleHits >= 1 || hits >= min(2, len(terms))
}

// firstFailure renders the first failed hard filter for the skip reason.
func firstFailure(r model.HardFilterResult) string {
	if len(r.Failed) == 0 {
		return i18n.L("autopilot.skip.filter")
	}
	return r.Failed[0].Detail
}

type scored struct {
	id  int64
	pre float64
}

func sortByPre(s []scored) {
	sort.SliceStable(s, func(i, j int) bool { return s[i].pre > s[j].pre })
}
