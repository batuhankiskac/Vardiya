package autopilot

import "testing"

// Round 74, reviewer B. The user changes the autopilot's settings while a batch is
// being scored (this takes minutes): the notification follows what is set now.
func TestR74BSettingsChangedDuringRun(t *testing.T) {
	base := Settings{Enabled: true, MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true}
	with := func(f func(*Settings)) Settings { s := base; f(&s); return s }
	for _, c := range []struct {
		name string
		set  Settings
		want int
	}{
		{"autopilot switched off", with(func(s *Settings) { s.Enabled = false }), 0},
		{"notification switched off", with(func(s *Settings) { s.Notify = false }), 0},
		{"control: saved unchanged", base, 1},
		{"control: another limit", with(func(s *Settings) { s.MaxExtractPerDay = 20 }), 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(base)
			e.seed("2026-12-16T06:30:00Z", standardJobs()[:2]...)
			e.mustRun("fetch")
			var ids []int64
			for _, j := range standardJobs()[:2] {
				ids = append(ids, e.ids[j.Title])
			}
			e.ext.complete(t, ids...)
			e.run.Match = duringMatch{e.eng, func() {
				if _, err := SaveSettings(ctx, e.st, c.set, e.clock); err != nil {
					t.Fatal(err)
				}
			}}
			e.mustRun("tick")
			if len(e.sent) != c.want {
				t.Errorf("%d notifications, want %d: %q", len(e.sent), c.want, e.sent)
			}
		})
	}
}
