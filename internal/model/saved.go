package model

// SavedSearch is a named inbox filter set shown in the left nav. Total and New
// are computed live by the store: Total is the number of jobs matching the
// filter now, New how many of them were first seen after LastViewedAt.
type SavedSearch struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Filter       JobFilter `json:"filter"`
	CreatedAt    string    `json:"createdAt"`
	LastViewedAt string    `json:"lastViewedAt"`
	Total        int       `json:"total"`
	New          int       `json:"new"`
}
