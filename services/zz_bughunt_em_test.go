package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntEM10(t *testing.T) {
	targets := []model.ResponseTarget{{JobID: 1, Company: "Acme", CompanySlug: "acme", State: string(model.StateApplied), URL: "https://acme.bamboohr.com/careers/1"}}
	m := emailimport.Message{From: "notifications@globex.bamboohr.com", FromName: "Globex", Subject: "Your application", Text: "Unfortunately we will not proceed with your application."}
	resp, ok := emailimport.ClassifyResponse(m)
	if !ok {
		t.Fatal("not classified")
	}
	if got, matched, _ := emailimport.MatchResponseTarget(resp, m, targets); matched {
		t.Errorf("Globex reply matched job of %s", got.Company)
	}
}
