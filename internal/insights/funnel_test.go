package insights

import (
	"math"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
)

func frow(source, role, state string, hist []string, s *float64) store.FunnelJob {
	return store.FunnelJob{Source: source, RoleCategory: role, UserState: state, HistoryStates: hist, MatchScore: s}
}

func close(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func funnelGroup(rows []FunnelGroup, value string) (FunnelGroup, bool) {
	for _, g := range rows {
		if g.Value == value {
			return g, true
		}
	}
	return FunnelGroup{}, false
}

func TestFunnelEmptyAndStagesOnly(t *testing.T) {
	rep := Funnel(nil)
	if rep.HasData || rep.Totals.Discovered != 0 || rep.Totals.Applied != 0 {
		t.Fatalf("empty report = %+v", rep)
	}
	if len(rep.ScoreBuckets) != 4 || rep.ScoreBuckets[0].Label != "<40" || rep.ScoreBuckets[3].Label != "75+" {
		t.Errorf("buckets = %+v", rep.ScoreBuckets)
	}
	if len(rep.ThresholdAdvice.Candidates) != 11 {
		t.Fatalf("candidates = %d, want 11", len(rep.ThresholdAdvice.Candidates))
	}
	for i, c := range rep.ThresholdAdvice.Candidates {
		if want := 40 + 5*i; c.Threshold != want {
			t.Errorf("candidate %d threshold = %d, want %d", i, c.Threshold, want)
		}
	}
	if rep.ThresholdAdvice.Recommended != nil || rep.ThresholdAdvice.MinSample != FunnelMinSample || rep.ThresholdAdvice.Reason == "" {
		t.Errorf("empty advice = %+v", rep.ThresholdAdvice)
	}
	if rep.BySource == nil || rep.ByRole == nil {
		t.Error("slices must be non-nil for JSON")
	}

	// Saved/preparing work without any application: HasData stays false and the
	// UI gets the "no application data" signal.
	savedOnly := Funnel([]store.FunnelJob{
		frow("lever", "software", "saved", nil, nil),
		frow("lever", "software", "preparing", []string{"saved", "preparing"}, nil),
	})
	if savedOnly.HasData || savedOnly.Totals.Applied != 0 {
		t.Fatalf("saved only: %+v", savedOnly)
	}
	if savedOnly.Totals.Discovered != 2 || savedOnly.Totals.Saved != 2 || savedOnly.Totals.Preparing != 1 {
		t.Errorf("saved only totals = %+v", savedOnly.Totals)
	}
	if savedOnly.Totals.ResponseRate != 0 || savedOnly.Totals.InterviewRate != 0 || savedOnly.Totals.OfferRate != 0 {
		t.Errorf("rates without applied must be 0: %+v", savedOnly.Totals)
	}
	if savedOnly.ThresholdAdvice.Recommended != nil || !strings.Contains(savedOnly.ThresholdAdvice.Reason, "başvuru") {
		t.Errorf("saved only advice = %+v", savedOnly.ThresholdAdvice)
	}
}

func TestFunnelAggregation(t *testing.T) {
	rows := []store.FunnelJob{
		// offer: reached saved/preparing/applied/interview/offer, score 80
		frow("lever", "software", "offer", []string{"saved", "preparing", "applied", "interview", "offer"}, new(80.0)),
		// interview, score 62
		frow("lever", "software", "interview", []string{"saved", "applied", "interview"}, new(62.0)),
		// applied then rejected, score 45
		frow("lever", "software", "rejected", []string{"applied", "rejected"}, new(45.0)),
		// interview then rejected, score 30
		frow("greenhouse", "data", "rejected", []string{"saved", "applied", "interview", "rejected"}, new(30.0)),
		// saved only with a score: excluded from score buckets/threshold
		frow("greenhouse", "data", "saved", nil, new(90.0)),
		// no history, no score, no tracker state
		frow("greenhouse", "", "new", nil, nil),
		// jumped straight to interview without ever applying
		frow("remoteok", "software", "interview", []string{"interview"}, new(70.0)),
		// applied but unscored (or unranked, which is returned as nil): counted
		// as applied, excluded from score buckets and threshold samples
		frow("lever", "software", "applied", []string{"applied"}, nil),
	}
	rep := Funnel(rows)
	want := FunnelTotals{
		Discovered: 8, Saved: 4, Preparing: 1, Applied: 5, Interview: 4, Offer: 1, Rejected: 2,
		Responses: 5, ResponseRate: 4.0 / 5.0, InterviewRate: 3.0 / 5.0, OfferRate: 1.0 / 5.0,
	}
	if rep.Totals != want {
		t.Errorf("totals = %+v\nwant     %+v", rep.Totals, want)
	}
	if !rep.HasData || rep.AppliedWithScore != 4 || rep.Totals.Discovered != 8 {
		t.Errorf("hasData=%v appliedWithScore=%d", rep.HasData, rep.AppliedWithScore)
	}

	// By source: ordered by applied desc, then interviewOrOffer, then value.
	if len(rep.BySource) != 3 {
		t.Fatalf("bySource = %+v", rep.BySource)
	}
	lever, _ := funnelGroup(rep.BySource, "lever")
	if lever != (FunnelGroup{Value: "lever", Applied: 4, InterviewOrOffer: 2, Rejected: 1, Offer: 1}) {
		t.Errorf("lever = %+v", lever)
	}
	gh, _ := funnelGroup(rep.BySource, "greenhouse")
	if gh != (FunnelGroup{Value: "greenhouse", Applied: 1, InterviewOrOffer: 1, Rejected: 1, Offer: 0}) {
		t.Errorf("greenhouse = %+v", gh)
	}
	ro, _ := funnelGroup(rep.BySource, "remoteok")
	if ro != (FunnelGroup{Value: "remoteok", Applied: 0, InterviewOrOffer: 1, Rejected: 0, Offer: 0}) {
		t.Errorf("remoteok = %+v", ro)
	}
	if rep.BySource[0].Value != "lever" || rep.BySource[1].Value != "greenhouse" || rep.BySource[2].Value != "remoteok" {
		t.Errorf("bySource order = %+v", rep.BySource)
	}

	// By role: empty role with no outcomes is omitted.
	if len(rep.ByRole) != 2 {
		t.Fatalf("byRole = %+v", rep.ByRole)
	}
	sw, _ := funnelGroup(rep.ByRole, "software")
	if sw != (FunnelGroup{Value: "software", Applied: 4, InterviewOrOffer: 3, Rejected: 1, Offer: 1}) {
		t.Errorf("software = %+v", sw)
	}
	data, _ := funnelGroup(rep.ByRole, "data")
	if data != (FunnelGroup{Value: "data", Applied: 1, InterviewOrOffer: 1, Rejected: 1, Offer: 0}) {
		t.Errorf("data = %+v", data)
	}

	// Score buckets only include ever-applied scored jobs.
	bucketsWant := []ScoreBucket{
		{Label: "<40", Applied: 1, InterviewOrOffer: 1, Rejected: 1, Offer: 0},
		{Label: "40-59", Applied: 1, InterviewOrOffer: 0, Rejected: 1, Offer: 0},
		{Label: "60-74", Applied: 1, InterviewOrOffer: 1, Rejected: 0, Offer: 0},
		{Label: "75+", Applied: 1, InterviewOrOffer: 1, Rejected: 0, Offer: 1},
	}
	for i, w := range bucketsWant {
		if rep.ScoreBuckets[i] != w {
			t.Errorf("bucket %d = %+v, want %+v", i, rep.ScoreBuckets[i], w)
		}
	}

	// Candidate thresholds over the four scored applied jobs.
	byThreshold := map[int]ThresholdCandidate{}
	for _, c := range rep.ThresholdAdvice.Candidates {
		byThreshold[c.Threshold] = c
	}
	if c := byThreshold[40]; c.Sample != 3 || c.InterviewOrOffer != 2 || c.Rejected != 1 || c.Offer != 1 || !close(c.PositiveRate, 2.0/3.0) {
		t.Errorf("candidate 40 = %+v", c)
	}
	if c := byThreshold[60]; c.Sample != 2 || c.InterviewOrOffer != 2 || !close(c.PositiveRate, 1) {
		t.Errorf("candidate 60 = %+v", c)
	}
	if c := byThreshold[80]; c.Sample != 1 || c.InterviewOrOffer != 1 || c.Rejected != 0 {
		t.Errorf("candidate 80 = %+v", c)
	}
	if c := byThreshold[85]; c.Sample != 0 || c.PositiveRate != 0 {
		t.Errorf("candidate 85 = %+v", c)
	}
	if rep.ThresholdAdvice.Recommended != nil {
		t.Errorf("4 scored applications are below min sample, got %d", *rep.ThresholdAdvice.Recommended)
	}
	if !strings.Contains(rep.ThresholdAdvice.Reason, "10") || !strings.Contains(rep.ThresholdAdvice.Reason, "4") {
		t.Errorf("reason = %q", rep.ThresholdAdvice.Reason)
	}
}

func appliedRows(scores []float64, outcomes []string) []store.FunnelJob {
	out := make([]store.FunnelJob, len(scores))
	for i, s := range scores {
		state := "applied"
		hist := []string{"applied"}
		switch outcomes[i] {
		case "interview":
			state = "interview"
			hist = append(hist, "interview")
		case "offer":
			state = "offer"
			hist = append(hist, "interview", "offer")
		case "rejected":
			state = "rejected"
			hist = append(hist, "rejected")
		}
		out[i] = frow("lever", "software", state, hist, new(s))
	}
	return out
}

func TestFunnelThresholdRecommendation(t *testing.T) {
	// A direct jump to rejected/interview without an applied record must never
	// push conversion rates above 100%: rates use the applied cohort numerator.
	rates := Funnel([]store.FunnelJob{
		frow("lever", "software", "interview", []string{"applied", "interview"}, new(75.0)),
		frow("lever", "software", "rejected", []string{"rejected"}, new(80.0)),
	})
	if rates.Totals.Applied != 1 || rates.Totals.Responses != 2 || rates.Totals.Interview != 1 || rates.Totals.Rejected != 1 {
		t.Errorf("rate fixture totals = %+v", rates.Totals)
	}
	if !close(rates.Totals.ResponseRate, 1) || !close(rates.Totals.InterviewRate, 1) || !close(rates.Totals.OfferRate, 0) {
		t.Errorf("rates = response %v interview %v offer %v", rates.Totals.ResponseRate, rates.Totals.InterviewRate, rates.Totals.OfferRate)
	}

	// Below the minimum sample: never recommended.
	few := Funnel(appliedRows([]float64{80, 80, 80, 80, 80}, []string{"offer", "interview", "interview", "interview", "interview"}))
	if few.ThresholdAdvice.Recommended != nil {
		t.Fatalf("recommended below min sample: %d", *few.ThresholdAdvice.Recommended)
	}
	if !strings.Contains(few.ThresholdAdvice.Reason, "en az 10") {
		t.Errorf("reason = %q", few.ThresholdAdvice.Reason)
	}

	// Enough sample but no positive outcome: no recommendation.
	noPos := Funnel(appliedRows(
		[]float64{80, 80, 80, 80, 80, 80, 80, 80, 80, 80},
		[]string{"rejected", "rejected", "applied", "applied", "applied", "applied", "applied", "applied", "applied", "applied"},
	))
	if noPos.ThresholdAdvice.Recommended != nil {
		t.Fatalf("recommended without positives: %d", *noPos.ThresholdAdvice.Recommended)
	}
	if !strings.Contains(noPos.ThresholdAdvice.Reason, "Pozitif sonuç") {
		t.Errorf("reason = %q", noPos.ThresholdAdvice.Reason)
	}

	// 10 jobs score 80 (7 interview/offer, 3 rejected) and 2 score 65 with no
	// outcomes: thresholds 40..65 see 12 samples at 7/12, thresholds 70..80
	// see 10 samples at 7/10. The best is 70 (sample reaches min at 70, ties
	// among 70/75/80 prefer the lower threshold).
	scores := []float64{80, 80, 80, 80, 80, 80, 80, 80, 80, 80, 65, 65}
	outcomes := []string{"offer", "interview", "interview", "interview", "interview", "interview", "interview", "rejected", "rejected", "rejected", "applied", "applied"}
	rep := Funnel(appliedRows(scores, outcomes))
	adv := rep.ThresholdAdvice
	if adv.Recommended == nil || *adv.Recommended != 70 {
		t.Fatalf("recommended = %v, reason=%q", adv.Recommended, adv.Reason)
	}
	if !strings.Contains(adv.Reason, "70") || !strings.Contains(adv.Reason, "10") {
		t.Errorf("reason = %q", adv.Reason)
	}
	byThreshold := map[int]ThresholdCandidate{}
	for _, c := range adv.Candidates {
		byThreshold[c.Threshold] = c
	}
	if c := byThreshold[65]; c.Sample != 12 || c.InterviewOrOffer != 7 || c.Rejected != 3 || !close(c.PositiveRate, 7.0/12.0) {
		t.Errorf("candidate 65 = %+v", c)
	}
	if c := byThreshold[70]; c.Sample != 10 || c.InterviewOrOffer != 7 || c.Rejected != 3 || c.Offer != 1 || !close(c.PositiveRate, 0.7) {
		t.Errorf("candidate 70 = %+v", c)
	}
	if c := byThreshold[85]; c.Sample != 0 || c.PositiveRate != 0 {
		t.Errorf("candidate 85 = %+v", c)
	}
	if rep.Totals.Offer != 1 || rep.Totals.Interview != 7 || rep.Totals.Rejected != 3 || rep.Totals.Responses != 10 {
		t.Errorf("totals = %+v", rep.Totals)
	}
}
