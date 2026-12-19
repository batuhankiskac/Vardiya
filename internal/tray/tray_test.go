package tray

import "testing"

func TestMenuLabels(t *testing.T) {
	tr := MenuLabels("tr", 2)
	if tr.Open != "Vardiya'yı aç" || tr.FetchAll != "Tümünü çek" || tr.Today != "Bugün: 2 hatırlatma" || tr.Quit != "Çıkış" {
		t.Errorf("tr = %+v", tr)
	}
	en := MenuLabels("en", 1)
	if en.Open != "Open Vardiya" || en.FetchAll != "Fetch all" || en.Today != "Today: 1 reminder" || en.Quit != "Quit" {
		t.Errorf("en = %+v", en)
	}
	if got := MenuLabels("", 0).Today; got != "Bugün: 0 hatırlatma" {
		t.Errorf("default = %q", got)
	}
}
