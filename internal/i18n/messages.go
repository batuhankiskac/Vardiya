package i18n

// messages holds every Go-side UI string. Keys: "<area>.<item>"; plural
// messages come in ".one"/".other" pairs (see TN). Add a key to every
// language; TestMessagesParity fails otherwise.
var messages = map[string]map[string]string{
	TR: {
		// Tray menu (internal/tray).
		"tray.open":        "Vardiya'yı aç",
		"tray.fetchAll":    "Tümünü çek",
		"tray.today.one":   "Bugün: %d hatırlatma",
		"tray.today.other": "Bugün: %d hatırlatma",
		"tray.quit":        "Çıkış",

		// Reminder notifications (internal/remind).
		"remind.deadline":           "Son başvuru",
		"remind.nextStep":           "Sonraki adım",
		"remind.title":              "%s: %s kaldı",
		"remind.titleToday":         "%s: bugün",
		"remind.body":               "%s · %s (%s)",
		"remind.lead.days.one":      "%d gün",
		"remind.lead.days.other":    "%d gün",
		"remind.lead.hours.one":     "%d saat",
		"remind.lead.hours.other":   "%d saat",
		"remind.lead.minutes.one":   "%d dakika",
		"remind.lead.minutes.other": "%d dakika",
		"remind.followUp.title":     "Başvuru hatırlatması: %d gün oldu",
		"remind.followUp.body":      "%s · %s — başvurunun üzerinden %d gün geçti, hâlâ yanıt yok.",

		// Reminder settings and test notification (services/remind.go).
		"remind.test.title":       "Vardiya hatırlatmaları çalışıyor",
		"remind.test.body":        "Mülakat, son başvuru ve takip hatırlatmaları böyle görünecek.",
		"remind.err.unsupported":  "bildirimler bu çalıştırmada desteklenmiyor",
		"remind.err.noPermission": "bildirim izni yok; önce \"İzin iste\"ye bas",
		"remind.err.quietFormat":  "sessiz saatler SS:DD biçiminde olmalı",
		"remind.perm.disabled":    "Bu çalıştırmada bildirimler kapalı (macOS'ta yalnızca kurulu uygulama paketinden çalışır).",
		"remind.perm.unreadable":  "İzin durumu okunamadı: %s",
		"remind.perm.granted":     "Bildirim izni verildi.",
		"remind.perm.missing":     "Bildirim izni yok. \"İzin iste\"ye bas; reddedildiyse sistem ayarlarından aç.",

		// Update check (services/update.go).
		"update.err.noReleasePage": "açılacak sürüm sayfası yok",
		"update.err.noBrowser":     "tarayıcı açılamadı",
	},
	EN: {
		"tray.open":        "Open Vardiya",
		"tray.fetchAll":    "Fetch all",
		"tray.today.one":   "Today: %d reminder",
		"tray.today.other": "Today: %d reminders",
		"tray.quit":        "Quit",

		"remind.deadline":           "Application deadline",
		"remind.nextStep":           "Next step",
		"remind.title":              "%s: %s left",
		"remind.titleToday":         "%s: today",
		"remind.body":               "%s · %s (%s)",
		"remind.lead.days.one":      "%d day",
		"remind.lead.days.other":    "%d days",
		"remind.lead.hours.one":     "%d hour",
		"remind.lead.hours.other":   "%d hours",
		"remind.lead.minutes.one":   "%d minute",
		"remind.lead.minutes.other": "%d minutes",
		"remind.followUp.title":     "Application follow-up: %d days",
		"remind.followUp.body":      "%s · %s — %d days since you applied, still no reply.",

		"remind.test.title":       "Vardiya reminders work",
		"remind.test.body":        "Interview, deadline and follow-up reminders will look like this.",
		"remind.err.unsupported":  "notifications are not supported in this run",
		"remind.err.noPermission": "no notification permission; press \"Ask for permission\" first",
		"remind.err.quietFormat":  "quiet hours must be in HH:MM format",
		"remind.perm.disabled":    "Notifications are off in this run (on macOS they only work from the installed app bundle).",
		"remind.perm.unreadable":  "Could not read the permission state: %s",
		"remind.perm.granted":     "Notification permission granted.",
		"remind.perm.missing":     "No notification permission. Press \"Ask for permission\"; if it was denied, allow it in system settings.",

		"update.err.noReleasePage": "no release page to open",
		"update.err.noBrowser":     "could not open the browser",
	},
}
