package salary

import (
	"github.com/batuhankiskac/vardiya/internal/model"
)

// ApplyToJob fills the structured salary fields of j from its SalaryText,
// so the store only ever writes values the calling layer parsed. After the
// call the structured fields always reflect SalaryText: a text Parse cannot
// read clears them (nil/""), the same columns the store used to clear itself.
// Callers that hand a job to the store (collect.Normalize and every
// UpsertJobs/ApplyFetch path) run this first; the startup backfill
// (services.BackfillSalaries) parses the same way row by row.
func ApplyToJob(j *model.Job) {
	r, ok := Parse(j.SalaryText)
	if !ok {
		j.SalaryMin, j.SalaryMax = nil, nil
		j.SalaryCurrency, j.SalaryPeriod, j.SalaryNet = "", "", nil
		return
	}
	min, max := r.Min, r.Max
	j.SalaryMin, j.SalaryMax = &min, &max
	j.SalaryCurrency, j.SalaryPeriod, j.SalaryNet = r.Currency, r.Period, r.Net
}
