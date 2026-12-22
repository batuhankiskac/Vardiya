package programs

import (
	"testing"
	"time"
)

func TestBughuntPG1(t *testing.T) {
	doc := `<html><body><header><a href="/apply">Başvur</a></header><p>Başvurular sona erdi.</p></body></html>`
	if d := DetectOpen(doc, "https://x.example/", time.Now()); d.Status != StatusClosed {
		t.Fatalf("closed page reported as %+v", d)
	}
}
