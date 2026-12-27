package youthall

import (
	"os"
	"strings"
	"testing"
)

// The class years a programme takes stand in the <header> of its page.
func TestH48ProgramKeepsItsClassYears(t *testing.T) {
	page, err := os.ReadFile("../programs/testdata/youthall_open.html")
	if err != nil {
		t.Fatal(err)
	}
	raw, _, ok := BuildRawJob(string(page), "https://www.youthall.com/tr/yetenek-programlari/aselsan-test")
	if !ok {
		t.Fatal("no programme read")
	}
	for _, want := range []string{"3. Sınıf", "4. Sınıf"} {
		if !strings.Contains(raw.DescriptionHTML, want) {
			t.Errorf("%q is missing in the stored text: %s", want, raw.DescriptionHTML)
		}
	}
	for _, bad := range []string{"İlanlar", "Başvuru süreci"} { // the menu of the site
		if strings.Contains(raw.DescriptionHTML, bad) {
			t.Errorf("%q does not belong in the text", bad)
		}
	}
}
