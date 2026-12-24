package webfetch

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/salary"
)

func r12bLD(body string) JobPostingLD {
	l := ParseJobPostings(`<script type="application/ld+json">{"@type":"JobPosting","title":"Cook",` + body + `}</script>`)
	return l[0]
}

// Numbers written as JSON numbers lost their trailing zeros: 45000 became 45.
func TestBughuntR12BNumericSalary(t *testing.T) {
	jp := r12bLD(`"baseSalary":{"@type":"MonetaryAmount","currency":"TRY","value":{"@type":"QuantitativeValue","minValue":45000,"maxValue":60000,"unitText":"MONTH"}}`)
	r, _ := salary.Parse(jp.SalaryText)
	if r.Min != 45000 || r.Max != 60000 {
		t.Errorf("salary text %q read as %v-%v, want 45000-60000", jp.SalaryText, r.Min, r.Max)
	}
}

// Postings 1200 and 12 of one employer got the same id: one replaced the other.
func TestBughuntR12BNumericIdentifier(t *testing.T) {
	a, b := r12bLD(`"identifier":{"@type":"PropertyValue","name":"Youthall","value":1200}`), r12bLD(`"identifier":{"@type":"PropertyValue","name":"Youthall","value":12}`)
	if a.Identifier != "1200" || a.Identifier == b.Identifier {
		t.Errorf("identifiers of 1200 and 12 are %q and %q", a.Identifier, b.Identifier)
	}
}

// A single amount, the simplest form schema.org allows.
func TestBughuntR12BSingleSalary(t *testing.T) {
	jp := r12bLD(`"baseSalary":{"@type":"MonetaryAmount","currency":"TRY","value":{"@type":"QuantitativeValue","value":"45000","unitText":"MONTH"}}`)
	if r, ok := salary.Parse(jp.SalaryText); !ok || r.Min != 45000 {
		t.Errorf("salary text %q, want 45000 TRY a month", jp.SalaryText)
	}
}

// Yearly pay in lira was read as monthly pay.
func TestBughuntR12BYearlySalary(t *testing.T) {
	jp := r12bLD(`"baseSalary":{"@type":"MonetaryAmount","currency":"TRY","value":{"@type":"QuantitativeValue","minValue":"900000","maxValue":"1200000","unitText":"YEAR"}}`)
	if r, _ := salary.Parse(jp.SalaryText); r.Period != salary.Year {
		t.Errorf("salary text %q read as per %s, want per year", jp.SalaryText, r.Period)
	}
}

// Date forms seen in job pages; the first is the example of Google's guide.
func TestBughuntR12BDeadlineForms(t *testing.T) {
	for _, s := range []string{"2027-03-18T00:00", "2027-03-18T23:59+03:00", "2027-03-18T23:59:59+0300", "2027-03-18 23:59:59"} {
		if ldTime(s) == "" {
			t.Errorf("validThrough %q was dropped", s)
		}
	}
}
