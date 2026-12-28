package services

import (
	"context"

	"github.com/batuhankiskac/vardiya/internal/insights"
	"github.com/batuhankiskac/vardiya/internal/interview"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// InsightsService serves the "İçgörüler" screen, learning plans, interview
// prep and the company card. Demand and market numbers are plain code over
// stored data; only plan generation and interview prep call a model.
type InsightsService struct {
	ins   *insights.Engine
	iv    *interview.Engine
	store *store.Store
}

// NewInsightsService binds the service.
func NewInsightsService(ins *insights.Engine, iv *interview.Engine, st *store.Store) *InsightsService {
	return &InsightsService{ins: ins, iv: iv, store: st}
}

// Skills reports skill demand. scope: "prefs" (jobs matching the profile
// preferences), "top" (best ranked jobs, topN of them) or "all".
func (s *InsightsService) Skills(ctx context.Context, scope string, topN int) (insights.DemandReport, error) {
	return s.ins.Report(ctx, scope, topN)
}

// Market counts the open pool by source, role, type, city, remote.
func (s *InsightsService) Market(ctx context.Context) (insights.MarketReport, error) {
	return s.ins.Market(ctx)
}

// Funnel reports stage reach counts, per-source and per-role outcomes,
// score-bucket outcomes and a threshold recommendation from the tracker
// history and stored match scores.
func (s *InsightsService) Funnel(ctx context.Context) (insights.FunnelReport, error) {
	rows, err := s.store.FunnelJobs(ctx)
	if err != nil {
		return insights.FunnelReport{}, err
	}
	return insights.Funnel(rows), nil
}

// Plans lists the saved learning plans.
func (s *InsightsService) Plans(ctx context.Context) ([]insights.Plan, error) {
	return s.ins.ListPlans(ctx)
}

// Plan returns the plan of a skill key (saved or a fresh suggestion), or null.
func (s *InsightsService) Plan(ctx context.Context, key string) (*insights.Plan, error) {
	return s.ins.GetPlan(ctx, key)
}

// GeneratePlan returns the stored plan of a skill or generates one (quality
// route). demand is the number of postings naming the skill (prompt context).
func (s *InsightsService) GeneratePlan(ctx context.Context, skill string, demand int, force bool) (*insights.Plan, error) {
	key := s.ins.SkillKey(skill)
	return s.ins.GeneratePlan(ctx, skill, demand, s.ins.ExampleTitles(ctx, key, 6), force)
}

// SavePlan keeps (true) or drops (false) a plan.
func (s *InsightsService) SavePlan(ctx context.Context, key string, saved bool) (*insights.Plan, error) {
	return s.ins.SetSaved(ctx, key, saved)
}

// SetPlanTask ticks or unticks one task of a plan.
func (s *InsightsService) SetPlanTask(ctx context.Context, key, taskID string, done bool) (*insights.Plan, error) {
	return s.ins.SetTaskDone(ctx, key, taskID, done)
}

// Interview returns the stored interview prep of a job, or null.
func (s *InsightsService) Interview(ctx context.Context, jobID int64) (*interview.Prep, error) {
	return s.iv.Get(ctx, jobID)
}

// GenerateInterview builds the questions in lang ("tr", "en", or "" for the
// posting-language heuristic), replacing an existing prep when force.
func (s *InsightsService) GenerateInterview(ctx context.Context, jobID int64, force bool, lang string) (*interview.Prep, error) {
	return s.iv.Generate(ctx, jobID, force, lang)
}

// SaveInterviewAnswer stores the user's practice answer.
func (s *InsightsService) SaveInterviewAnswer(ctx context.Context, jobID int64, questionID, text string) (*interview.Prep, error) {
	return s.iv.SaveAnswer(ctx, jobID, questionID, text)
}

// InterviewFeedback asks the model to review the saved practice answer.
func (s *InsightsService) InterviewFeedback(ctx context.Context, jobID int64, questionID string) (*interview.Prep, error) {
	return s.iv.Feedback(ctx, jobID, questionID)
}

// DeleteInterview removes the prep of a job.
func (s *InsightsService) DeleteInterview(ctx context.Context, jobID int64) error {
	return s.iv.Delete(ctx, jobID)
}

// CompanyCard builds the card of a company slug.
func (s *InsightsService) CompanyCard(ctx context.Context, slug string) (insights.CompanyCard, error) {
	return insights.Company(ctx, s.store, slug)
}

// CompanyCardForJob builds the card of a job's company.
func (s *InsightsService) CompanyCardForJob(ctx context.Context, jobID int64) (insights.CompanyCard, error) {
	j, err := s.store.GetJob(ctx, jobID)
	if err != nil {
		return insights.CompanyCard{}, err
	}
	key := s.store.EmployerKey(ctx, j)
	c, err := insights.Company(ctx, s.store, key)
	if err == nil && key != j.EmployerSlug { // written when all of them shared one card
		c.SourceNotes, err = s.store.CompanyNotes(ctx, j.EmployerSlug)
	}
	if err == nil {
		c.MergedNotes, err = s.store.MergedNotes(ctx, jobID)
	}
	return c, err
}

// SaveCompanyNotes stores the user's notes about a company.
func (s *InsightsService) SaveCompanyNotes(ctx context.Context, slug, notes string) error {
	return s.store.SetCompanyNotes(ctx, slug, notes)
}

// Salary reports the pay stated in postings (median and interquartile range
// of monthly gross-equivalent TRY per role and city, foreign-currency pay
// separately). scope as in Skills.
func (s *InsightsService) Salary(ctx context.Context, scope string, topN int) (insights.SalaryReport, error) {
	return s.ins.Salary(ctx, scope, topN)
}
