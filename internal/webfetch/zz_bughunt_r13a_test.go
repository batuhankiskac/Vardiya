package webfetch

import "testing"

func TestBughuntR13ASalaryWithoutAmount(t *testing.T) {
	for _, s := range []string{
		`"baseSalary":"Competitive"`, `"baseSalary":{"@type":"MonetaryAmount","currency":"TRY","value":"Belirtilmemiş"}`,
		`"baseSalary":{"@type":"MonetaryAmount","currency":"TRY","value":{"@type":"QuantitativeValue","value":"Rekabetçi","unitText":"MONTH"}}`,
		`"baseSalary":{"@type":"MonetaryAmount","currency":"TRY","value":{"@type":"QuantitativeValue","minValue":"","maxValue":"","unitText":"MONTH"}}`,
		`"baseSalary":{"@type":"MonetaryAmount","currency":"TRY","value":{"@type":"QuantitativeValue","value":null,"unitText":"MONTH"}}`,
	} {
		if jp := r12bLD(s); jp.SalaryText != "" {
			t.Errorf("%s: salary text %q, want none", s, jp.SalaryText)
		}
	}
}
