package services

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestUILanguageSettingDrivesGoTexts(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	app := &AppService{store: st}
	t.Cleanup(func() { i18n.SetCurrent(i18n.TR) }) // SetUIState switches the process-wide language
	var got []string
	app.OnLanguage = func(l string) { got = append(got, l) }

	rs := NewRemindService(st) // no notifier: Permission reports "disabled"
	if msg := rs.Permission().Message; msg != i18n.T(i18n.TR, "remind.perm.disabled") {
		t.Errorf("default language should be Turkish, got %q", msg)
	}
	if err := app.SetUIState(ctx, i18n.SettingKey, "de"); err == nil {
		t.Error("unsupported language should be rejected")
	}
	if err := app.SetUIState(ctx, i18n.SettingKey, "en"); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "en" {
		t.Errorf("OnLanguage calls = %v", got)
	}
	if msg := rs.Permission().Message; msg != i18n.T(i18n.EN, "remind.perm.disabled") {
		t.Errorf("after switch: %q", msg)
	}
	if err := rs.SendTest(); err == nil || err.Error() != "notifications are not supported in this run" {
		t.Errorf("SendTest error = %v", err)
	}
	// Other ui.* keys do not trigger the hook.
	if err := app.SetUIState(ctx, "ui.theme", "dark"); err != nil || len(got) != 1 {
		t.Errorf("ui.theme: err=%v calls=%v", err, got)
	}
}
