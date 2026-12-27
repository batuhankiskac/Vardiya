package webfetch

import (
	"strings"
	"testing"
)

// The header and footer of the posting itself are not those of the site.
func TestH48HeaderOfThePosting(t *testing.T) {
	page := `<body><header><nav>Ana sayfa</nav>Site menüsü</header>
<main><article>
<header><h1>Hemşire</h1><p>Örnek Hastanesi · İzmir · Yarı zamanlı</p></header>
<p>Servisimizde vardiyalı çalışacak, ilaç takibini yapacak ve hastalarla ilgilenecek bir ekip arkadaşı arıyoruz.</p>
<footer>Son başvuru: 15 Ocak 2027</footer>
</article></main><footer>Çerez politikası</footer></body>`
	_, text := ReadableText(page)
	for _, want := range []string{"İzmir", "Yarı zamanlı", "15 Ocak 2027"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q of the posting is missing in %q", want, text)
		}
	}
	for _, bad := range []string{"Site menüsü", "Çerez politikası"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q of the site is in %q", bad, text)
		}
	}
}
