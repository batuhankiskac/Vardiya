package model

// TrackingInfo is everything the tracker knows about one job.
type TrackingInfo struct {
	JobID        int64  `json:"jobId"`
	State        string `json:"state"`
	Notes        string `json:"notes"`
	NextAction   string `json:"nextAction"`
	NextActionAt string `json:"nextActionAt"`
	Contact      string `json:"contact"`
	// DeadlineAt is the user-set deadline ("" = none set); ExtractedDeadline is
	// jobs.deadline_at; EffectiveDeadline is the one that counts.
	DeadlineAt        string        `json:"deadlineAt"`
	ExtractedDeadline string        `json:"extractedDeadline"`
	EffectiveDeadline string        `json:"effectiveDeadline"`
	History           []StateChange `json:"history"`
}

// TrackingUpdate is what the UI saves. Time fields are TimeFormat strings or "".
type TrackingUpdate struct {
	Notes        string `json:"notes"`
	NextAction   string `json:"nextAction"`
	NextActionAt string `json:"nextActionAt"`
	Contact      string `json:"contact"`
	DeadlineAt   string `json:"deadlineAt"`
}

// StateChange is one entry of a job's state history.
type StateChange struct {
	From string `json:"from"`
	To   string `json:"to"`
	At   string `json:"at"`
}

// TrackedJob is a compact row for the kanban board, table and deadline views.
type TrackedJob struct {
	ID             int64     `json:"id"`
	Title          string    `json:"title"`
	Company        string    `json:"company"`
	City           string    `json:"city"`
	URL            string    `json:"url"`
	State          UserState `json:"state"`
	Closed         bool      `json:"closed"`
	MatchScore     int       `json:"matchScore"` // -1 = not scored
	Deadline       string    `json:"deadline"`   // effective deadline
	NextAction     string    `json:"nextAction"`
	NextActionAt   string    `json:"nextActionAt"`
	Contact        string    `json:"contact"`
	HasNotes       bool      `json:"hasNotes"`
	AppliedAt      string    `json:"appliedAt"`      // last application; taking back an answer set by mistake is none
	StateChangedAt string    `json:"stateChangedAt"` // last state transition, else first seen
}

// DeadlineItem is one entry of the "Son tarihler" view.
type DeadlineItem struct {
	JobID   int64     `json:"jobId"`
	Title   string    `json:"title"`
	Company string    `json:"company"`
	State   UserState `json:"state"`
	Kind    string    `json:"kind"`  // "deadline" | "action"
	Label   string    `json:"label"` // "Son başvuru" or the next-action text
	At      string    `json:"at"`
}

// DeadlineGroups buckets items by urgency relative to "now" (local calendar days).
type DeadlineGroups struct {
	Overdue []DeadlineItem `json:"overdue"`
	Today   []DeadlineItem `json:"today"`
	Week    []DeadlineItem `json:"week"` // tomorrow .. 7 days ahead
	Later   []DeadlineItem `json:"later"`
}

// WeeklySummary counts state transitions since the start of the current week.
type WeeklySummary struct {
	Since      string `json:"since"`
	Applied    int    `json:"applied"`
	Responses  int    `json:"responses"` // moved to interview, offer or rejected
	Interviews int    `json:"interviews"`
	Offers     int    `json:"offers"`
}
