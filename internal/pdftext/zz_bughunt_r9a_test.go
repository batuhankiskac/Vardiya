package pdftext

import (
	"strings"
	"testing"
)

func TestBughuntR9ADotNet(t *testing.T) {
	text, err := viaGo(pt4BuildPDF("BT /F1 12 Tf 1 0 0 1 72 720 Tm [(Python)] TJ 1 0 0 1 120 720 Tm [(.NET)] TJ 1 0 0 1 160 720 Tm [(Go)] TJ ET"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(text); got != "Python .NET Go" {
		t.Errorf("text = %q", text)
	}
}
