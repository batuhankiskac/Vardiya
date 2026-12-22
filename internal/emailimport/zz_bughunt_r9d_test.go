package emailimport

import (
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

// Found by fuzzing: a body with 8-bit letters and no charset gave invalid or
// unreadable text.
func TestBughuntR9DBodyWithoutCharset(t *testing.T) {
	body, _ := charmap.Windows1254.NewEncoder().String("Satış Uzmanı başvurunuz için teşekkür ederiz")
	m, err := ParseMessage([]byte("From: ik@example.com\nSubject: " + body + "\nContent-Type: text/plain\n\n" + body + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.Text, "Satış Uzmanı başvurunuz") {
		t.Errorf("text = %q", m.Text)
	}
	if !strings.HasPrefix(m.Subject, "Satış Uzmanı") {
		t.Errorf("subject = %q", m.Subject)
	}
	ms, err := ParseInput([]byte("<body>" + body + "</body>"))
	if err != nil || !strings.Contains(ms[0].HTML, "Satış Uzmanı") {
		t.Errorf("pasted: %v %v", ms, err)
	}
}
