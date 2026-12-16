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

// CompanyCard is the card shown from a job.
type CompanyCard struct {
	Slug    string         `json:"slug"`
	Name    string         `json:"name"`
	Website string         `json:"website"`
	Jobs    []CompanyJob   `json:"jobs"` // open first, then closed
	Open    int            `json:"open"`
	History CompanyHistory `json:"history"`
	Notes   string         `json:"notes"`
}

// Company builds the card of a company slug: every job of it in the pool,
// the user's own history with it and the saved notes.
func Company(ctx context.Context, st *store.Store, slug string) (CompanyCard, error) {
	c := CompanyCard{Slug: slug, Jobs: []CompanyJob{}}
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
	if cs, err := st.Companies(ctx); err == nil {
		for _, co := range cs {
			if co.Slug == slug {
				c.Name, c.Website = co.Name, co.Website
			}
		}
	}
	if c.Notes, err = st.CompanyNotes(ctx, slug); err != nil {
		return c, err
	}
	return c, nil
}
