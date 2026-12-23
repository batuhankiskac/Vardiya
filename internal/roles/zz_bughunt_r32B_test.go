package roles

import "testing"

// A wrong category hides the job from everybody who chose the right one.
func TestBughuntR32BCommonTitles(t *testing.T) {
	for title, want := range map[string]string{
		"Güvenlik Personeli": Other, "Silahsız Güvenlik Elemanı": Other, "Güvenlik Amiri": Other, "Security Officer": Other,
		"Siber Güvenlik Elemanı": Security, "Siber Güvenlik Uzmanı": Security, "Siber Güvenlik Eğitmeni": Education,
		"Information Security Officer": Security, "Bulut Güvenlik Mühendisi": Security,
		"İş Güvenlik Uzmanı": Engineering, "İş Güvenliği Uzmanı": Engineering,
		"Acil Tıp Teknisyeni": Healthcare, "Diyaliz Teknikeri": Healthcare, "Elektrik Teknikeri": Manufacturing,
		"Hasta Danışmanı": Healthcare, "Hasta Kabul Personeli": Healthcare, "Hastane Müdürü": Healthcare, "Hasta Bakım Elemanı": Healthcare,
		"Care Assistant": Healthcare, "Senior Care Assistant": Healthcare, "Care Worker": Healthcare, "Support Worker": Healthcare,
		"Customer Care Assistant": CustomerSvc, "Factory Worker": Manufacturing, "Production Support Worker": Manufacturing,
		"Shop Assistant": Hospitality, "Customer Assistant": Hospitality, "Office Assistant": HRAdmin, "Nursery Assistant": Education,
		"Usta Öğretici": Education, "Kaynak Ustası": Manufacturing,
		"Müşteri Danışmanı": CustomerSvc, "Emlak Danışmanı": SalesMarket, "Gayrimenkul Danışmanı": SalesMarket,
		"SAP Danışmanı": Operations, "Satış Danışmanı": Hospitality,
		"Solutions Architect": Software, "Çözüm Mimarı": Software, "Landscape Architect": Engineering, "Cloud Solutions Architect": DevOps,
	} {
		if got := FromTitle(title, ""); got != want {
			t.Errorf("%s: %q, want %q", title, got, want)
		}
	}
}
