package insights

import (
	"context"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// CompanyJob is one posting of a company in the pool.
type CompanyJob struct {
	ID             int64   `json:"id"`
	Title          string  `json:"title"`
	City           string  `json:"city"`
	EmploymentType string  `json:"employmentType"`
	FirstSeenAt    string  `json:"firstSeenAt"`
	Closed         bool    `json:"closed"`
	UserState      string  `json:"userState"`
	AppStatus      string  `json:"appStatus"`
	MatchStatus    string  `json:"matchStatus"`
	MatchScore     float64 `json:"matchScore"`
}

// CompanyHistory counts what the user did with the company's jobs.
type CompanyHistory struct {
	Saved     int `json:"saved"`
	Preparing int `json:"preparing"`
	Applied   int `json:"applied"`
	Interview int `json:"interview"`
	Offer     int `json:"offer"`
	Rejected  int `json:"rejected"`
}

// CompanyOutcomes counts the distinct company jobs that ever reached each
// outcome stage.
type CompanyOutcomes struct {
	Applied   int `json:"applied"`
	Interview int `json:"interview"`
	Offer     int `json:"offer"`
	Rejected  int `json:"rejected"`
}

// CompanyTransition is one recorded user-state change of a company job.
type CompanyTransition struct {
	JobID    int64  `json:"jobId"`
	JobTitle string `json:"jobTitle"`
	From     string `json:"from"`
	To       string `json:"to"`
	At       string `json:"at"`
}

// CompanyCard is the card shown from a job.
type CompanyCard struct {
	Slug    string         `json:"slug"`
	Name    string         `json:"name"`
	Website string         `json:"website"`
	Jobs    []CompanyJob   `json:"jobs"` // open first, then closed
	Open    int            `json:"open"`
	History CompanyHistory `json:"history"` // current user_state snapshot
	// Reached counts distinct jobs that ever reached each stage (current
	// state plus recorded history).
	Reached CompanyHistory `json:"reached"`
	// Outcomes is the ever-reached subset for the outcome stages.
	Outcomes CompanyOutcomes `json:"outcomes"`
	// Transitions lists recent recorded state changes, newest first.
	Transitions []CompanyTransition `json:"transitions"`
	Notes       string              `json:"notes"`
	// SourceNotes are older notes kept for a source that does not name the employer.
	SourceNotes string `json:"sourceNotes"`
	// MergedNotes are the notes written under another spelling of the employer, of the
	// copies merged into the job.
	MergedNotes string `json:"mergedNotes"`
	// NotesUpdatedAt is the last saved time of the notes ("" when none).
	NotesUpdatedAt string `json:"notesUpdatedAt"`
}

const companyTransitionLimit = 12

// Company builds the card of a company slug: every job of it in the pool,
// the user's own history with it and the saved notes.
func Company(ctx context.Context, st *store.Store, slug string) (CompanyCard, error) {
	c := CompanyCard{Slug: slug, Jobs: []CompanyJob{}, Transitions: []CompanyTransition{}}
	rows, err := st.InsightRows(ctx, slug)
	if err != nil {
		return c, err
	}
	for _, r := range rows {
		if c.Name == "" {
			c.Name = r.Company
		}
		c.Jobs = append(c.Jobs, CompanyJob{ID: r.ID, Title: r.Title, City: r.City, EmploymentType: r.EmploymentType, FirstSeenAt: r.FirstSeenAt,
			Closed: r.Closed, UserState: r.UserState, AppStatus: r.AppStatus, MatchStatus: r.MatchStatus, MatchScore: r.MatchScore})
		if !r.Closed {
			c.Open++
		}
		switch model.UserState(r.UserState) {
		case model.StateSaved:
			c.History.Saved++
		case model.StatePreparing:
			c.History.Preparing++
		case model.StateApplied:
			c.History.Applied++
		case model.StateInterview:
			c.History.Interview++
		case model.StateOffer:
			c.History.Offer++
		case model.StateRejected:
			c.History.Rejected++
		}
	}
	// Open jobs first; the SQL order (newest first) is kept inside each group.
	open := c.Jobs[:0:0]
	closed := []CompanyJob{}
	for _, j := range c.Jobs {
		if j.Closed {
			closed = append(closed, j)
		} else {
			open = append(open, j)
		}
	}
	c.Jobs = append(open, closed...)
	// Sources the user switched off count too: their jobs are still in the pool.
	if cs, err := st.SourceStatuses(ctx); err == nil {
		for _, s := range cs {
			co := s.Company
			if co.Slug == slug || !co.ATS.IsFeed() && store.EmployerSlug(co.Name) == slug {
				c.Name, c.Website = co.Name, co.Website
			}
		}
	}
	reached, err := st.CompanyReachedStates(ctx, slug)
	if err != nil {
		return c, err
	}
	for _, states := range reached {
		for _, state := range states {
			switch model.UserState(state) {
			case model.StateSaved:
				c.Reached.Saved++
			case model.StatePreparing:
				c.Reached.Preparing++
			case model.StateApplied:
				c.Reached.Applied++
			case model.StateInterview:
				c.Reached.Interview++
			case model.StateOffer:
				c.Reached.Offer++
			case model.StateRejected:
				c.Reached.Rejected++
			}
		}
	}
	c.Outcomes = CompanyOutcomes{Applied: c.Reached.Applied, Interview: c.Reached.Interview, Offer: c.Reached.Offer, Rejected: c.Reached.Rejected}
	trs, err := st.CompanyTransitions(ctx, slug, companyTransitionLimit)
	if err != nil {
		return c, err
	}
	for _, t := range trs {
		c.Transitions = append(c.Transitions, CompanyTransition{JobID: t.JobID, JobTitle: t.JobTitle, From: t.From, To: t.To, At: t.At})
	}
	if c.Notes, c.NotesUpdatedAt, err = st.CompanyNotesWithTime(ctx, slug); err != nil {
		return c, err
	}
	return c, nil
}
