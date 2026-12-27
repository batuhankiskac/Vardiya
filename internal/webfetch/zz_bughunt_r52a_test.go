// file: internal/webfetch/zz_bughunt_r52a_test.go
package webfetch

import (
	"strings"
	"testing"
)

// The footer of the posting itself may link to the form and to a PDF.
func TestR52PostingFooterWithTwoLinks(t *testing.T) {
	const duties = `<div>Servisimizde vardiyalı çalışacak ve hastalarla ilgilenecek bir ekip arkadaşı arıyoruz.</div>`
	for name, footer := range map[string]string{
		"control: one link":  `Son başvuru: 15 Ocak 2027. Maaş: 45.000 TL net. <a href="/apply/7">Hemen başvur</a>`,
		"apply and download": `Son başvuru: 15 Ocak 2027. Maaş: 45.000 TL net. <a href="/apply/7">Hemen başvur</a> <a href="/7.pdf">PDF</a>`,
	} {
		_, text := ReadableText(`<body><main><h1>Hemşire</h1><p>İzmir</p>` + duties + `<footer>` + footer + `</footer></main></body>`)
		if !strings.Contains(text, "15 Ocak 2027") {
			t.Errorf("%s: the deadline is missing in %q", name, text)
		}
	}
}
