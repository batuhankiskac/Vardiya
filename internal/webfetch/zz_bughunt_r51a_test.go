// file: internal/webfetch/zz_bughunt_r51a_test.go
package webfetch

import (
	"strings"
	"testing"
)

// The site's footer inside <main> is no part of the posting because it has some
// words besides its links.
func TestR51SiteFooterInMain(t *testing.T) {
	const duties = `<div>Servisimizde vardiyalı çalışacak ve hastalarla ilgilenecek bir ekip arkadaşı arıyoruz.</div>`
	for name, c := range map[string]struct{ footer, bad, want string }{
		"control: links only":        {`<a href="/c">Çerez politikası</a><a href="/k">KVKK</a>`, "Çerez", "vardiyalı"},
		"control: deadline and mail": {`Son başvuru: 15 Ocak 2027, <a href="mailto:ik@ornek.com">ik@ornek.com</a>`, "", "15 Ocak 2027"},
		"copyright and address":      {`<p>© 2026 Örnek A.Ş. Tüm hakları saklıdır. Merkez Mah. No: 5 Ankara</p><a href="/c">Çerez politikası</a><a href="/k">KVKK</a>`, "Ankara", "vardiyalı"},
		"other jobs": {`<h3>Benzer ilanlar</h3><ul><li><a href="/1">Ebe</a> Ankara, tam zamanlı, 45.000 TL, Özel Umut Hastanesi</li><li><a href="/2">Fizyoterapist</a> Bursa, yarı zamanlı</li></ul>`,
			"45.000 TL", "vardiyalı"},
	} {
		_, text := ReadableText(`<body><main><h1>Hemşire</h1><p>İzmir</p>` + duties + `<footer>` + c.footer + `</footer></main></body>`)
		if !strings.Contains(text, c.want) {
			t.Errorf("%s: %q is missing in %q", name, c.want, text)
		}
		if c.bad != "" && strings.Contains(text, c.bad) {
			t.Errorf("%s: %q is in %q", name, c.bad, text)
		}
	}
}
