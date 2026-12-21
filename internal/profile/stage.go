package profile

import "time"

// Stage returns the effective career stage: the explicit preference, or
// "student" when an education entry has no end date / ends in the future,
// otherwise "experienced" when there is any full-time/part-time/self-employed
// experience, otherwise "new_grad". The result drives student-only features
// (Programs, class-year/GPA filters, internship answers) and the CV order.
func (p *Profile) Stage(now time.Time) string {
	if p == nil {
		return ""
	}
	if p.Preferences.CareerStage != "" {
		return p.Preferences.CareerStage
	}
	for _, e := range p.Education {
		if e.Start == "" {
			continue
		}
		if end, ok := studyEnd(e.End); e.End == "" || ok && !end.Before(now.AddDate(0, 0, -1)) {
			return StageStudent
		}
	}
	for _, x := range p.Experience {
		switch x.Type {
		// An untyped entry is not evidence of paid work (older profiles left
		// internships untyped), so only explicit employment types count.
		case "full_time", "part_time", "self_employed":
			if x.Company != "" {
				return StageExperienced
			}
		}
	}
	return StageNewGrad
}

// StudentMode reports whether student-only features apply.
func (p *Profile) StudentMode(now time.Time) bool {
	s := p.Stage(now)
	return s == StageStudent || s == StageNewGrad
}

// WantedSeniority returns the seniority levels the user wants: the explicit
// list, else a default per career stage. Matching treats a posting whose
// seniority is unknown as wanted ("unknown never excludes").
func (p *Profile) WantedSeniority(now time.Time) []string {
	if p != nil && len(p.Preferences.SeniorityLevels) > 0 {
		return p.Preferences.SeniorityLevels
	}
	switch p.Stage(now) {
	case StageStudent, StageNewGrad:
		return []string{"intern", "junior"}
	case StageCareerChange:
		return []string{"intern", "junior", "mid"}
	default:
		return SeniorityLevels
	}
}
