package model

// EmailResponse kinds, mirroring internal/emailimport.ResponseKind.
const (
	ResponseKindInterview = "interview"
	ResponseKindOffer     = "offer"
	ResponseKindRejected  = "rejected"
	ResponseKindReceived  = "received"
)

// EmailResponse is one processed application-response e-mail. JobTitle and
// Company are joined from jobs for display; JobID is 0 when the e-mail could
// not be matched unambiguously.
type EmailResponse struct {
	MessageID  string `json:"messageId"`
	JobID      int64  `json:"jobId"`
	JobTitle   string `json:"jobTitle"`
	Company    string `json:"company"`
	Kind       string `json:"kind"`
	Subject    string `json:"subject"`
	FromAddr   string `json:"fromAddr"`
	ReceivedAt string `json:"receivedAt"`
	FromState  string `json:"fromState"`
	ToState    string `json:"toState"`
	Excerpt    string `json:"excerpt"`
	CreatedAt  string `json:"createdAt"`
}

// EmailResponseSummary is the result of one response scan.
type EmailResponseSummary struct {
	Scanned    int  `json:"scanned"`    // messages fetched and parsed
	Detected   int  `json:"detected"`   // classified as an application response
	Updated    int  `json:"updated"`    // jobs whose tracker state advanced
	Unmatched  int  `json:"unmatched"`  // responses with no unique tracked job
	Duplicates int  `json:"duplicates"` // already processed Message-IDs
	Skipped    int  `json:"skipped"`    // messages over the IMAP size limit
	More       bool `json:"more"`       // the per-check cap was hit
}

// ResponseTarget is a tracked job a response can move (applied or interview).
type ResponseTarget struct {
	JobID       int64  `json:"jobId"`
	Title       string `json:"title"`
	Company     string `json:"company"`
	CompanySlug string `json:"companySlug"`
	URL         string `json:"url"`
	State       string `json:"state"`
	Website     string `json:"website"`
	AppliedAt   string `json:"appliedAt"` // when the job was last marked as applied, "" when unknown
}

// CalendarExport is the outcome of "Takvimi dışa aktar". Path is empty when
// the user cancelled the save dialog.
type CalendarExport struct {
	Path   string `json:"path"`
	Bytes  int    `json:"bytes"`
	Events int    `json:"events"`
}
