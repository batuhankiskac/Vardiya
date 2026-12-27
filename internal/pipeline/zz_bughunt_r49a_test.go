// file: internal/pipeline/zz_bughunt_r49a_test.go
package pipeline

import (
	"strings"
	"testing"
)

const r49SiteHeader = `<header class="site-header"><a href="/">Örnek Kariyer</a><a href="/staj">Staj ilanları</a><a href="/uzaktan">Uzaktan çalışma ilanları</a><a href="/giris">Giriş yap</a></header>`
const r49SiteFooter = `<footer class="site-footer">© 2026 Örnek Kariyer A.Ş. Levent, İstanbul. Çerez politikası. Kişisel verilerin korunması. Başvuru formu.</footer>`

// A page whose posting is loaded by script has no text of its own.
func TestR49SiteFrameInsideMainIsNoPosting(t *testing.T) {
	const url = "https://kariyer.example.com/ilan/12"
	shell := func(open, end string) string {
		return `<html><head><title>Hemşire - Örnek Kariyer</title></head><body>` + open + r49SiteHeader + `<div id="root"></div>` + r49SiteFooter + end + `</body></html>`
	}
	if raw, _, _, err := rawJobFromPage(url, shell("", "")); err == nil { // control
		t.Errorf("control: read %q", raw.DescriptionHTML)
	}
	if raw, _, _, err := rawJobFromPage(url, shell(`<main id="app">`, `</main>`)); err == nil {
		t.Errorf("a posting made of the menu and the footer of the site: %q", raw.DescriptionHTML)
	}
}

func TestR49SiteFrameInsideMainIsNotInTheText(t *testing.T) {
	const posting = `<article><header><h1>Hemşire</h1><p>Örnek Hastanesi · İzmir</p></header><p>Servisimizde vardiyalı çalışacak, ilaç takibini yapacak ve hastalarla ilgilenecek bir ekip arkadaşı arıyoruz.</p><footer>Son başvuru: 15 Ocak 2027</footer></article>`
	raw, _, _, err := rawJobFromPage("https://kariyer.example.com/ilan/12", `<html><head><title>Hemşire</title></head><body><main id="app">`+r49SiteHeader+posting+r49SiteFooter+`</main></body></html>`)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"İzmir", "15 Ocak 2027"} { // control
		if !strings.Contains(raw.DescriptionHTML, want) {
			t.Errorf("control: %q is missing", want)
		}
	}
	for _, bad := range []string{"Staj ilanları", "Uzaktan çalışma", "Levent"} {
		if strings.Contains(raw.DescriptionHTML, bad) {
			t.Errorf("%q of the site is in the posting", bad)
		}
	}
}
