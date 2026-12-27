// file: internal/webfetch/zz_bughunt_r50a_test.go
package webfetch

import (
	"strings"
	"testing"
)

// The employer's name is mostly a link, and so is the address to apply to.
func TestR50PostingHeaderWithALink(t *testing.T) {
	const duties = `<div>Servisimizde vardiyalı çalışacak ve hastalarla ilgilenecek bir ekip arkadaşı arıyoruz.</div>`
	for name, c := range map[string]struct {
		page      string
		want, bad []string
	}{
		"control: no link": {`<body><main><header><h2>Hemşire</h2><span>Örnek Hastanesi, İzmir</span></header>` + duties + `</main></body>`, []string{"İzmir", "vardiyalı"}, nil},
		"control: site menu": {`<body><main><header><nav><a href="/">Ana sayfa</a></nav></header>` + duties + `<footer><a href="/c">Çerez politikası</a><a href="/k">KVKK</a><a href="/i">İletişim</a></footer></main></body>`,
			[]string{"vardiyalı"}, []string{"Ana sayfa", "Çerez"}},
		"employer is a link": {`<body><main><header><h2>Hemşire</h2><a href="/ornek">Örnek Hastanesi</a><span>İzmir, yarı zamanlı</span></header>` + duties + `</main></body>`, []string{"vardiyalı", "İzmir"}, nil},
		"deadline and mail":  {`<body><main><h1>Hemşire</h1>` + duties + `<footer>Son başvuru: 15 Ocak 2027, <a href="mailto:ik@ornek.com">ik@ornek.com</a></footer></main></body>`, []string{"vardiyalı", "15 Ocak 2027"}, nil},
	} {
		_, text := ReadableText(c.page)
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s: %q is missing in %q", name, w, text)
			}
		}
		for _, b := range c.bad {
			if strings.Contains(text, b) {
				t.Errorf("%s: %q is in %q", name, b, text)
			}
		}
	}
}
