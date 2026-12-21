package i18n

// Data-quality flags (internal/quality) and other short messages that do not
// belong to a larger area.
func init() {
	register(map[string]string{
		"svc.watchNewJob":          "Yeni ilan: %s",
		"svc.saveCalendar":         "Takvimi kaydet",
		"svc.unsupportedATS":       "desteklenmeyen ATS: %q",
		"svc.boardExists":          "bu pano zaten ekli",
		"svc.nothingToAdd":         "eklenecek madde yok",
		"profile.variantExists":    "bu adda bir varyant zaten var: %s",
		"profile.mainNotDeletable": "ana profil silinemez",
		"quality.noLink":           "İlanın açılabilir bir başvuru bağlantısı yok.",
		"quality.stale.age":        "İlan %d gün önce yayınlanmış (60 günden eski); büyük olasılıkla artık açık değil.",
		"quality.stale.unseen":     "İlan, kaynağın son başarılı taramasında görülmedi.",
		"quality.dup.one":          "Aynı ilan başka bir kaynakta da var.",
		"quality.dup.other":        "Aynı ilan diğer kaynaklarda da var.",
		"quality.sus.prefix":       "Şüpheli olabilir: %s.",
		"quality.sus.noCompany":    "şirket adı yok",
		"quality.sus.paidTraining": "ücret karşılığı eğitim isteniyor",
		"quality.sus.prepay":       "ön ödeme / kayıt ücreti isteniyor",
		"quality.sus.deposit":      "başvurandan para yatırması isteniyor",
		"quality.sus.upfront":      "peşin ödeme / ücret isteniyor",
		"quality.sus.getRich":      "aşırı kazanç / şüpheli iş vaadi",
		"quality.sus.personalMail": "başvuru yalnızca kişisel e-postaya yönlendiriyor (%s)",
	}, map[string]string{
		"svc.watchNewJob":          "New posting: %s",
		"svc.saveCalendar":         "Save the calendar",
		"svc.unsupportedATS":       "unsupported ATS: %q",
		"svc.boardExists":          "this board has already been added",
		"svc.nothingToAdd":         "there are no bullets to add",
		"profile.variantExists":    "a variant with this name already exists: %s",
		"profile.mainNotDeletable": "the main profile cannot be deleted",
		"quality.noLink":           "The posting has no usable application link.",
		"quality.stale.age":        "The posting was published %d days ago (older than 60 days); it is probably closed.",
		"quality.stale.unseen":     "The posting was not seen in the source's last successful scan.",
		"quality.dup.one":          "The same posting also exists in another source.",
		"quality.dup.other":        "The same posting also exists in other sources.",
		"quality.sus.prefix":       "May be suspicious: %s.",
		"quality.sus.noCompany":    "no company name",
		"quality.sus.paidTraining": "asks you to pay for training",
		"quality.sus.prepay":       "asks for an upfront / registration fee",
		"quality.sus.deposit":      "asks the applicant to transfer money",
		"quality.sus.upfront":      "asks for upfront payment / a fee",
		"quality.sus.getRich":      "excessive earnings / dubious job promise",
		"quality.sus.personalMail": "applications go only to a personal email (%s)",
	})
}
