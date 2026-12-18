package model

// WatchedCompany is one employer on the target-company watchlist.
type WatchedCompany struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	OpenJobs  int    `json:"openJobs"`  // currently open jobs of this company
	CreatedAt string `json:"createdAt"` // when the watch was added
}

// WatchedJob is a new open posting of a watched employer, used to decide
// whether a notification should be shown.
type WatchedJob struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Company     string `json:"company"`
	CompanySlug string `json:"companySlug"`
	WatchedName string `json:"watchedName"` // watchlist display name, falling back to Company
}
