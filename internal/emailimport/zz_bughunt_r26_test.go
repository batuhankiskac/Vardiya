package emailimport

import (
	"testing"
	"unicode/utf8"
)

// EM-91: a header that names UTF-8 and holds other bytes gave invalid text.
func TestBughuntR26BrokenEncodedWord(t *testing.T) {
	m, err := ParseMessage([]byte("From: a@b.co\r\nSubject: =?utf-8?Q?Ba=C5=9Fvuru_=D3M?=\r\n\r\nhi\r\n"))
	if err != nil || !utf8.ValidString(m.Subject) || m.Subject != "Başvuru \uFFFDM" {
		t.Errorf("%q %v", m.Subject, err)
	}
}
