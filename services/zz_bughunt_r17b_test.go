package services

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/autopilot"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/winstate"
)

// Every stored setting with unusable content loads as something the app can save again.
func TestBughuntR17BCorruptSettings(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, v := range []string{"", "null", "{}", "[]", "x", `{"enabled":true}`, `{"topN":-1,"threshold":999,"rerankClass":"z","maxExtractPerDay":"a","rerankTopK":0,"scoring":{},"embedding":null}`, `{"quietOn":true,"quietStart":"99:99"}`, `{"w":1,"h":-5}`, "1e9", "-3"} {
		for _, k := range []string{match.SettingKey, autopilot.SettingKey, SettingRemind, winstate.Key, "data.auto_backup_hours", "data.last_auto_backup", "sources.auto_refresh_hours", "ui.language", "routing.bulk", settingIMAPConfig, settingIMAPState} {
			if err := st.SetSetting(ctx, k, v); err != nil {
				t.Fatal(err)
			}
		}
		if err := match.SaveSettings(ctx, st, match.LoadSettings(ctx, st)); err != nil {
			t.Errorf("%q match: %v", v, err)
		}
		if _, err := autopilot.SaveSettings(ctx, st, autopilot.LoadSettings(ctx, st), time.Now()); err != nil {
			t.Errorf("%q autopilot: %v", v, err)
		}
		r := NewRemindService(st)
		if err := r.SaveConfig(ctx, r.Config(ctx)); err != nil {
			t.Errorf("%q remind: %v", v, err)
		}
		d := NewDataService(st, t.TempDir(), "1")
		if i, err := d.GetAutoBackupInfo(ctx); err != nil || i.Hours != 0 {
			t.Errorf("%q auto backup: %+v %v", v, i, err)
		}
		if h, err := (&SourceService{store: st}).AutoRefreshHours(ctx); err != nil || h < 0 {
			t.Errorf("%q refresh: %d %v", v, h, err)
		}
		if l := i18n.FromSettings(ctx, st); l != i18n.TR && l != i18n.EN {
			t.Errorf("%q language %q", v, l)
		}
	}
}
