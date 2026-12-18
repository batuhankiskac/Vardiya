package insights

import (
	"fmt"
	"math"
	"sort"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// FunnelMinSample is the minimum number of ever-applied jobs with a ranked
// fit score at or above a candidate threshold before a threshold can be
// recommended.
const FunnelMinSample = 10

// funnelThresholds are the candidate score thresholds (40..90 step 5).
var funnelThresholds = []int{40, 45, 50, 55, 60, 65, 70, 75, 80, 85, 90}

// FunnelTotals are the ever-reached stage counts and the conversion rates
// derived from them. Rates use only jobs in the ever-applied cohort as
// numerator over Applied (0 when applied = 0), so a direct state jump to
// interview/offer/rejected without an applied entry still appears in stage
// counts but can never push a rate above 100%.
type FunnelTotals struct {
	Discovered    int     `json:"discovered"` // every job row in the database
	Saved         int     `json:"saved"`
	Preparing     int     `json:"preparing"`
	Applied       int     `json:"applied"`
	Interview     int     `json:"interview"`
	Offer         int     `json:"offer"`
	Rejected      int     `json:"rejected"`
	Responses     int     `json:"responses"`     // distinct jobs reaching interview, offer or rejected
	ResponseRate  float64 `json:"responseRate"`  // applied jobs with interview/offer/rejected / applied
	InterviewRate float64 `json:"interviewRate"` // applied jobs reaching interview / applied
	OfferRate     float64 `json:"offerRate"`     // applied jobs reaching offer / applied
}

// FunnelGroup is the outcome breakdown of one source or role category.
type FunnelGroup struct {
	Value            string `json:"value"`
	Applied          int    `json:"applied"`
	InterviewOrOffer int    `json:"interviewOrOffer"` // distinct jobs ever reaching interview or offer
	Rejected         int    `json:"rejected"`
	Offer            int    `json:"offer"`
}

// ScoreBucket is the outcome breakdown of one ranked-fit-score band among
// ever-applied jobs with a ranked score (match_status = 'ranked').
type ScoreBucket struct {
	Label            string `json:"label"`
	Applied          int    `json:"applied"`
	InterviewOrOffer int    `json:"interviewOrOffer"`
	Rejected         int    `json:"rejected"`
	Offer            int    `json:"offer"`
}

// ThresholdCandidate is the outcome of requiring the ranked match_score >=
// Threshold among ever-applied jobs with a ranked score.
type ThresholdCandidate struct {
	Threshold        int     `json:"threshold"`
	Sample           int     `json:"sample"` // applied jobs with score >= threshold
	InterviewOrOffer int     `json:"interviewOrOffer"`
	Rejected         int     `json:"rejected"`
	Offer            int     `json:"offer"`
	PositiveRate     float64 `json:"positiveRate"` // interviewOrOffer / sample (0 when sample = 0)
}

// ThresholdAdvice is the calibration recommendation for the "only suitable"
// threshold. Recommended is nil until FunnelMinSample jobs share a candidate
// threshold and at least one positive outcome exists.
type ThresholdAdvice struct {
	Recommended *int                 `json:"recommended"`
	MinSample   int                  `json:"minSample"`
	Reason      string               `json:"reason"`
	Candidates  []ThresholdCandidate `json:"candidates"`
}

// FunnelReport is the "Huni" tab.
//
// Definitions:
//   - A job "reached" a stage when its current user_state is that stage OR
//     job_state_history has a to_state entry for it, so stage counts describe
//     the ever-reached funnel rather than the current board.
//   - Discovered counts every job row, including hidden and closed jobs.
//   - Responses counts distinct jobs that reached interview, offer or rejected.
//   - ResponseRate, InterviewRate and OfferRate count only jobs that ever
//     reached applied in the numerator and divide by Applied (0 when no job
//     reached applied), so rates stay within 0..1 even when jobs jump directly
//     to interview/offer/rejected without an applied history entry.
//   - BySource and ByRole count jobs that reached each outcome, grouped by
//     source and role_category (empty keys are kept as-is).
//   - ScoreBuckets and ThresholdAdvice only include jobs that ever reached
//     applied and have a non-null ranked match_score (match_status =
//     'ranked'); filtered/prefiltered placeholder zeros are excluded. Buckets
//     are <40, 40-59, 60-74 and 75+. Recommended picks the candidate threshold
//     (40..90 step 5) with at least FunnelMinSample scored applied jobs and
//     the highest positive (interview or offer) rate; ties prefer the lower
//     threshold.
type FunnelReport struct {
	Totals           FunnelTotals    `json:"totals"`
	BySource         []FunnelGroup   `json:"bySource"`
	ByRole           []FunnelGroup   `json:"byRole"`
	ScoreBuckets     []ScoreBucket   `json:"scoreBuckets"`
	ThresholdAdvice  ThresholdAdvice `json:"thresholdAdvice"`
	HasData          bool            `json:"hasData"`          // at least one job ever reached applied
	AppliedWithScore int             `json:"appliedWithScore"` // ever-applied jobs with a ranked match_score
}

var funnelBucketLabels = []string{"<40", "40-59", "60-74", "75+"}

type funnelAcc struct {
	applied, interviewOrOffer, rejected, offer int
}

// Funnel aggregates raw job rows into the funnel report.
func Funnel(rows []store.FunnelJob) FunnelReport {
	rep := FunnelReport{
		BySource:     []FunnelGroup{},
		ByRole:       []FunnelGroup{},
		ScoreBuckets: make([]ScoreBucket, len(funnelBucketLabels)),
		ThresholdAdvice: ThresholdAdvice{
			MinSample:  FunnelMinSample,
			Candidates: make([]ThresholdCandidate, len(funnelThresholds)),
		},
	}
	for i, label := range funnelBucketLabels {
		rep.ScoreBuckets[i] = ScoreBucket{Label: label}
	}
	for i, t := range funnelThresholds {
		rep.ThresholdAdvice.Candidates[i] = ThresholdCandidate{Threshold: t}
	}

	buckets := make([]funnelAcc, len(rep.ScoreBuckets))
	bySource := map[string]*funnelAcc{}
	byRole := map[string]*funnelAcc{}
	totals := &rep.Totals
	var appliedResponses, appliedInterview, appliedOffer int

	for _, row := range rows {
		totals.Discovered++
		reached := reachedStates(row)
		applied := reached[string(model.StateApplied)]
		interview := reached[string(model.StateInterview)]
		offer := reached[string(model.StateOffer)]
		rejected := reached[string(model.StateRejected)]
		interviewOrOffer := interview || offer

		if reached[string(model.StateSaved)] {
			totals.Saved++
		}
		if reached[string(model.StatePreparing)] {
			totals.Preparing++
		}
		if applied {
			totals.Applied++
		}
		if interview {
			totals.Interview++
		}
		if offer {
			totals.Offer++
		}
		if rejected {
			totals.Rejected++
		}
		if interviewOrOffer || rejected {
			totals.Responses++
		}
		if applied {
			if interviewOrOffer || rejected {
				appliedResponses++
			}
			if interview {
				appliedInterview++
			}
			if offer {
				appliedOffer++
			}
		}

		if applied || interviewOrOffer || rejected || offer {
			addGroup(bySource, row.Source, applied, interviewOrOffer, rejected, offer)
			addGroup(byRole, row.RoleCategory, applied, interviewOrOffer, rejected, offer)
		}

		if !applied || row.MatchScore == nil {
			continue
		}
		rep.AppliedWithScore++
		score := *row.MatchScore
		b := &buckets[scoreBucketIndex(score)]
		b.applied++
		if interviewOrOffer {
			b.interviewOrOffer++
		}
		if rejected {
			b.rejected++
		}
		if offer {
			b.offer++
		}
		for i := range rep.ThresholdAdvice.Candidates {
			c := &rep.ThresholdAdvice.Candidates[i]
			if score >= float64(c.Threshold) {
				c.Sample++
				if interviewOrOffer {
					c.InterviewOrOffer++
				}
				if rejected {
					c.Rejected++
				}
				if offer {
					c.Offer++
				}
			}
		}
	}

	rep.HasData = totals.Applied > 0
	if totals.Applied > 0 {
		applied := float64(totals.Applied)
		totals.ResponseRate = float64(appliedResponses) / applied
		totals.InterviewRate = float64(appliedInterview) / applied
		totals.OfferRate = float64(appliedOffer) / applied
	}
	for i, b := range buckets {
		rep.ScoreBuckets[i].Applied = b.applied
		rep.ScoreBuckets[i].InterviewOrOffer = b.interviewOrOffer
		rep.ScoreBuckets[i].Rejected = b.rejected
		rep.ScoreBuckets[i].Offer = b.offer
	}
	rep.BySource = funnelGroups(bySource)
	rep.ByRole = funnelGroups(byRole)
	rep.ThresholdAdvice.Recommended, rep.ThresholdAdvice.Reason = recommendThreshold(totals.Applied, rep.AppliedWithScore, rep.ThresholdAdvice.Candidates)
	return rep
}

// reachedStates is the union of the job's current state and its history
// targets, so jobs without history rows still count for their current state.
func reachedStates(row store.FunnelJob) map[string]bool {
	out := map[string]bool{}
	if row.UserState != "" {
		out[row.UserState] = true
	}
	for _, s := range row.HistoryStates {
		if s != "" {
			out[s] = true
		}
	}
	return out
}

func addGroup(groups map[string]*funnelAcc, value string, applied, interviewOrOffer, rejected, offer bool) {
	g := groups[value]
	if g == nil {
		g = &funnelAcc{}
		groups[value] = g
	}
	if applied {
		g.applied++
	}
	if interviewOrOffer {
		g.interviewOrOffer++
	}
	if rejected {
		g.rejected++
	}
	if offer {
		g.offer++
	}
}

func scoreBucketIndex(score float64) int {
	switch {
	case score < 40:
		return 0
	case score < 60:
		return 1
	case score < 75:
		return 2
	default:
		return 3
	}
}

func funnelGroups(groups map[string]*funnelAcc) []FunnelGroup {
	out := make([]FunnelGroup, 0, len(groups))
	for value, g := range groups {
		out = append(out, FunnelGroup{Value: value, Applied: g.applied, InterviewOrOffer: g.interviewOrOffer, Rejected: g.rejected, Offer: g.offer})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Applied != out[j].Applied {
			return out[i].Applied > out[j].Applied
		}
		if out[i].InterviewOrOffer != out[j].InterviewOrOffer {
			return out[i].InterviewOrOffer > out[j].InterviewOrOffer
		}
		if out[i].Rejected != out[j].Rejected {
			return out[i].Rejected > out[j].Rejected
		}
		return out[i].Value < out[j].Value
	})
	return out
}

// recommendThreshold returns the recommended threshold (nil when none) and a
// Turkish explanation for the UI.
func recommendThreshold(applied, withScore int, candidates []ThresholdCandidate) (*int, string) {
	for i := range candidates {
		c := &candidates[i]
		if c.Sample > 0 {
			c.PositiveRate = float64(c.InterviewOrOffer) / float64(c.Sample)
		}
	}
	if applied == 0 {
		return nil, "Henüz başvuru verisi yok."
	}
	if withScore < FunnelMinSample {
		return nil, fmt.Sprintf("Eşik önerisi için en az %d puanlı başvuru gerekli (şu an %d).", FunnelMinSample, withScore)
	}
	bestIdx := -1
	bestRate := -1.0
	anySample := false
	for i := range candidates {
		c := &candidates[i]
		if c.Sample < FunnelMinSample {
			continue
		}
		anySample = true
		if c.InterviewOrOffer == 0 {
			continue
		}
		// Candidates are ascending by threshold; strict ">" prefers the
		// lower threshold on equal positive rates.
		if c.PositiveRate > bestRate {
			bestRate, bestIdx = c.PositiveRate, i
		}
	}
	if !anySample {
		maxSample := 0
		for _, c := range candidates {
			if c.Sample > maxSample {
				maxSample = c.Sample
			}
		}
		return nil, fmt.Sprintf("Eşik önerisi için bir eşiğin üzerinde en az %d puanlı başvuru gerekli (şu an en fazla %d).", FunnelMinSample, maxSample)
	}
	if bestIdx < 0 {
		return nil, "Pozitif sonuç (mülakat veya teklif) görülmeden eşik önerilemez."
	}
	best := candidates[bestIdx]
	reason := fmt.Sprintf("%d puan ve üzeri %d başvuruda %d mülakat/teklif (%%%d) görüldü.", best.Threshold, best.Sample, best.InterviewOrOffer, int(math.Round(best.PositiveRate*100)))
	return new(best.Threshold), reason
}
