package i18n

// Autopilot run summaries, notes, skip reasons, notifications and the weekly
// digest document (internal/autopilot, main.go busy reasons).
func init() {
	register(map[string]string{
		"busy.fetch":    "kaynak çekimi sürüyor",
		"busy.match":    "eşleştirme sürüyor",
		"busy.youthall": "Youthall çekimi sürüyor",

		"err.invalidKey":      "geçersiz anahtar",
		"err.invalidLanguage": "geçersiz dil",

		"autopilot.err.disabled":     "otomatik pilot kapalı",
		"autopilot.err.running":      "otomatik pilot zaten çalışıyor",
		"autopilot.err.extractLimit": "günlük ayrıştırma sınırı 0 ile 1000 arasında olmalı",
		"autopilot.err.rerankLimit":  "günlük puanlama sınırı 0 ile 1000 arasında olmalı",
		"autopilot.err.topK":         "tek turda puanlanacak ilan sayısı 1 ile 100 arasında olmalı",

		"autopilot.summary.newJobs":  "%d yeni ilan (%d uygun görüldü, %d elendi)",
		"autopilot.summary.extract":  "%d ayrıştırma",
		"autopilot.summary.rerank":   "%d puanlama",
		"autopilot.summary.notified": "%d uygun ilan bildirildi",

		"autopilot.note.fillProfile":     "önce profilini doldur",
		"autopilot.note.retryLater":      "%s; sonra denenecek",
		"autopilot.note.extractFailed":   "ayrıştırma başlatılamadı: %s",
		"autopilot.busy.extractQueue":    "ayrıştırma kuyruğunda başka işler var",
		"autopilot.waiting.provider":     "Yapay zekâ sağlayıcısı yanıt vermiyor ya da anahtarı reddetti; bir süre sonra yeniden denenecek",
		"autopilot.waiting.extractLimit": "Günlük ayrıştırma sınırı doldu; kalan ilanlar yarın işlenir",
		"autopilot.waiting.rerankLimit":  "Günlük puanlama sınırı doldu; kalan ilanlar yarın işlenir",

		"autopilot.skip.notNew":         "ilan artık yeni değil",
		"autopilot.skip.noKeyword":      "anahtar kelime eşleşmesi yok",
		"autopilot.skip.deleted":        "ilan silinmiş",
		"autopilot.skip.extractFailed":  "ayrıştırma başarısız",
		"autopilot.skip.extractTimeout": "ayrıştırma zaman aşımı",
		"autopilot.skip.waitedTooLong":  "puanlama için çok bekledi",
		"autopilot.skip.rerankFailed":   "puanlama başarısız",
		"autopilot.skip.filter":         "uygunluk filtresi",

		"autopilot.notify.title.one":   "%d yeni uygun ilan",
		"autopilot.notify.title.other": "%d yeni uygun ilan",
		"autopilot.notify.more":        "+%d ilan daha",

		"digest.title":          "Vardiya haftalık özet",
		"digest.summary":        "Özet",
		"digest.statsList":      "- Yeni ilan: %d\n- Gönderilen başvuru: %d\n- Yanıt: %d (mülakat %d, teklif %d)\n- Yaklaşan tarih: %d\n\n",
		"digest.top":            "En uygun ilanlar (puan %d ve üzeri)",
		"digest.topEmpty":       "Bu hafta eşiği geçen yeni ilan yok.",
		"digest.topLine":        "%d. **%s · %s** — %d puan",
		"digest.applied":        "Gönderilen başvurular",
		"digest.appliedEmpty":   "Bu hafta başvuru gönderilmedi.",
		"digest.responses":      "Yanıtlar",
		"digest.responsesEmpty": "Bu hafta yanıt gelmedi.",
		"digest.upcoming":       "Yaklaşan son tarihler ve adımlar",
		"digest.upcomingEmpty":  "Önümüzdeki üç haftada kayıtlı tarih yok.",
		"digest.stat.newJobs":   "yeni ilan",
		"digest.stat.applied":   "başvuru",
		"digest.stat.responses": "yanıt",
		"digest.stat.upcoming":  "yaklaşan tarih",
		"digest.htmlLang":       "tr",

		"state.applied": "başvuruldu", "state.interview": "mülakat", "state.offer": "teklif", "state.rejected": "olumsuz",
		"state.saved": "kaydedildi", "state.preparing": "hazırlanıyor", "state.new": "yeni",
	}, map[string]string{
		"busy.fetch":    "a source fetch is running",
		"busy.match":    "matching is running",
		"busy.youthall": "a Youthall fetch is running",

		"err.invalidKey":      "invalid key",
		"err.invalidLanguage": "invalid language",

		"autopilot.err.disabled":     "autopilot is off",
		"autopilot.err.running":      "autopilot is already running",
		"autopilot.err.extractLimit": "daily extraction limit must be between 0 and 1000",
		"autopilot.err.rerankLimit":  "daily scoring limit must be between 0 and 1000",
		"autopilot.err.topK":         "jobs scored per run must be between 1 and 100",

		"autopilot.summary.newJobs":  "%d new jobs (%d plausible, %d dropped)",
		"autopilot.summary.extract":  "%d extractions",
		"autopilot.summary.rerank":   "%d scored",
		"autopilot.summary.notified": "%d good matches notified",

		"autopilot.note.fillProfile":     "fill in your profile first",
		"autopilot.note.retryLater":      "%s; will retry later",
		"autopilot.note.extractFailed":   "could not start extraction: %s",
		"autopilot.busy.extractQueue":    "other jobs are in the extraction queue",
		"autopilot.waiting.provider":     "The AI provider is not answering or refused the key; it is tried again after a pause",
		"autopilot.waiting.extractLimit": "Daily extraction limit reached; the remaining jobs are processed tomorrow",
		"autopilot.waiting.rerankLimit":  "Daily scoring limit reached; the remaining jobs are processed tomorrow",

		"autopilot.skip.notNew":         "job is no longer new",
		"autopilot.skip.noKeyword":      "no keyword match",
		"autopilot.skip.deleted":        "job was deleted",
		"autopilot.skip.extractFailed":  "extraction failed",
		"autopilot.skip.extractTimeout": "extraction timed out",
		"autopilot.skip.waitedTooLong":  "waited too long to be scored",
		"autopilot.skip.rerankFailed":   "scoring failed",
		"autopilot.skip.filter":         "fit filter",

		"autopilot.notify.title.one":   "%d new good match",
		"autopilot.notify.title.other": "%d new good matches",
		"autopilot.notify.more":        "+%d more",

		"digest.title":          "Vardiya weekly digest",
		"digest.summary":        "Summary",
		"digest.statsList":      "- New jobs: %d\n- Applications sent: %d\n- Responses: %d (interviews %d, offers %d)\n- Upcoming dates: %d\n\n",
		"digest.top":            "Best matches (score %d and above)",
		"digest.topEmpty":       "No new job passed the threshold this week.",
		"digest.topLine":        "%d. **%s · %s** — score %d",
		"digest.applied":        "Applications sent",
		"digest.appliedEmpty":   "No applications were sent this week.",
		"digest.responses":      "Responses",
		"digest.responsesEmpty": "No responses this week.",
		"digest.upcoming":       "Upcoming deadlines and steps",
		"digest.upcomingEmpty":  "No dates recorded in the next three weeks.",
		"digest.stat.newJobs":   "new jobs",
		"digest.stat.applied":   "applications",
		"digest.stat.responses": "responses",
		"digest.stat.upcoming":  "upcoming dates",
		"digest.htmlLang":       "en",

		"state.applied": "applied", "state.interview": "interview", "state.offer": "offer", "state.rejected": "rejected",
		"state.saved": "saved", "state.preparing": "preparing", "state.new": "new",
	})
}
