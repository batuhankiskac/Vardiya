package doctext

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// h48PDF is a PDF with the given Encrypt dictionary; its password is not empty.
func h48PDF(encrypt string) []byte {
	var b strings.Builder
	b.WriteString("%PDF-1.7\n")
	var at []int
	for i, o := range []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>", encrypt} {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	b.WriteString("xref\n0 5\n0000000000 65535 f \n")
	for _, p := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", p)
	}
	id := strings.Repeat("ab", 16)
	fmt.Fprintf(&b, "trailer\n<< /Size 5 /Root 1 0 R /Encrypt 4 0 R /ID [<%s> <%s>] >>\nstartxref\n%d\n%%%%EOF\n", id, id, xref)
	return []byte(b.String())
}

// A CV with a password: the user has to learn that the password is the reason, in
// the language of the app.
func TestH48PasswordProtectedCV(t *testing.T) {
	old := i18n.Current()
	defer i18n.SetCurrent(old)
	hex := func(n int) string { return strings.Repeat("5c", n) }
	files := map[string][]byte{
		"rc4.pdf": h48PDF("<< /Filter /Standard /V 2 /R 3 /Length 128 /P -44 /O <" + hex(32) + "> /U <" + hex(32) + "> >>"),
		"aes256.pdf": h48PDF("<< /Filter /Standard /V 5 /R 6 /Length 256 /P -44 /O <" + hex(48) + "> /U <" + hex(48) + "> /OE <" + hex(32) + "> /UE <" + hex(32) +
			"> /Perms <" + hex(16) + "> /CF << /StdCF << /CFM /AESV3 /AuthEvent /DocOpen /Length 32 >> >> /StmF /StdCF /StrF /StdCF >>"),
		"word.docx": append([]byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"), make([]byte, 4096)...), // Word puts an encrypted DOCX into an OLE file
	}
	for lang, word := range map[string]*regexp.Regexp{i18n.TR: regexp.MustCompile(`(?i)parola|şifre`), i18n.EN: regexp.MustCompile(`(?i)password`)} {
		i18n.SetCurrent(lang)
		for name, data := range files {
			_, _, err := Extract(context.Background(), name, data)
			if err == nil || !word.MatchString(err.Error()) || strings.Contains(err.Error(), "malformed") || lang == i18n.TR && strings.Contains(err.Error(), "encrypt") {
				t.Errorf("%s %s: %v", lang, name, err)
			}
		}
	}
}
