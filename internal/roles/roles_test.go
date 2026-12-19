package roles

import (
	"reflect"
	"testing"
)

func TestFromTitle(t *testing.T) {
	cases := []struct{ title, dept, want string }{
		// technology (pre-v0.8 behaviour)
		{"Backend Developer Intern", "", Software},
		{"Yazılım Geliştirme Stajyeri", "", Software},
		{"Frontend Engineer", "", Software},
		{"Software Engineer", "", Software},
		{"Bilgisayar Mühendisi", "", Software},
		{"Mobil Uygulama Geliştirici", "", Software},
		{"Siber Güvenlik Stajyeri", "", Security},
		{"Application Security Engineer", "", Security},
		{"Gömülü Yazılım Mühendisi", "", Hardware},
		{"FPGA Design Intern", "", Hardware},
		{"Elektrik Mühendisi", "", Hardware},
		{"DevOps Engineer", "", DevOps},
		{"IT Infrastructure Internship", "", DevOps},
		{"Bilgi İşlem Destek Uzmanı", "", DevOps},
		{"Data Scientist Intern", "", Data},
		{"Veri Analisti Stajyeri", "", Data},
		{"Machine Learning Engineer", "", Data},
		{"Product Manager", "", Product},
		{"UX Designer", "", Product},
		{"Grafik Tasarımcı", "", Product},
		{"Product Specialist", "", Product},
		{"Product Operations Intern", "", Product},
		// non-software engineering
		{"İnşaat Mühendisi", "", Engineering},
		{"Makine Mühendisi", "", Engineering},
		{"Endüstri Mühendisi Stajyeri", "", Engineering},
		{"Kimya Mühendisi", "", Engineering},
		{"Civil Engineer", "", Engineering},
		{"Mechanical Engineer", "", Engineering},
		{"Industrial Engineer", "", Engineering},
		{"Chemical Engineer", "", Engineering},
		{"Engineer", "", Engineering},
		{"Mimar", "", Engineering},
		{"İş Güvenliği Uzmanı", "", Engineering},
		{"Stajyer", "Engineering", Engineering},
		// healthcare
		{"Hemşire", "", Healthcare},
		{"Registered Nurse", "", Healthcare},
		{"Uzman Doktor", "", Healthcare},
		{"İşyeri Hekimi", "", Healthcare},
		{"Eczacı", "", Healthcare},
		{"Pharmacist", "", Healthcare},
		{"Ebe", "", Healthcare},
		{"Fizyoterapist", "", Healthcare},
		{"Laborant", "", Healthcare},
		{"Laboratuvar Teknisyeni", "", Healthcare},
		{"Hasta Bakıcı", "", Healthcare},
		// education
		{"Matematik Öğretmeni", "", Education},
		{"English Teacher", "", Education},
		{"Bilişim Teknolojileri Öğretmeni", "", Education},
		{"Yazılım Eğitmeni", "", Education},
		{"Araştırma Görevlisi", "", Education},
		{"Research Assistant", "", Education},
		{"Akademisyen", "", Education},
		// finance
		{"Muhasebe Uzmanı", "", Finance},
		{"Accountant", "", Finance},
		{"Finance Intern", "", Finance},
		{"Bankacılık Stajyeri", "", Finance},
		{"Internal Auditor", "", Finance},
		{"Sigorta Uzmanı", "", Finance},
		{"Kredi Analisti", "", Finance},
		{"SMMM", "", Finance},
		{"Vergi Uzman Yardımcısı", "", Finance},
		// sales & marketing
		{"Satış Temsilcisi", "", SalesMarket},
		{"Sales Representative", "", SalesMarket},
		{"Pazarlama Stajyeri", "", SalesMarket},
		{"Digital Marketing Specialist", "", SalesMarket},
		{"Sosyal Medya Uzmanı", "", SalesMarket},
		{"İçerik Üreticisi", "", SalesMarket},
		{"Growth Specialist", "", SalesMarket},
		{"Customer Success Specialist", "", SalesMarket},
		{"Tıbbi Mümessil", "", SalesMarket},
		{"Satış Mühendisi", "", SalesMarket},
		// HR & admin
		{"Uzun Dönem İnsan Kaynakları Stajyeri", "", HRAdmin},
		{"HR Business Partner", "", HRAdmin},
		{"İşe Alım Uzmanı", "", HRAdmin},
		{"Talent Operations Intern", "", HRAdmin},
		{"Talent Partner", "", HRAdmin},
		{"Ofis Asistanı", "", HRAdmin},
		{"İdari İşler Sorumlusu", "", HRAdmin},
		{"Yönetici Asistanı", "", HRAdmin},
		{"Sekreter", "", HRAdmin},
		{"Veri Giriş Elemanı", "", HRAdmin},
		// customer service
		{"Çağrı Merkezi Müşteri Temsilcisi", "", CustomerSvc},
		{"Call Center Agent", "", CustomerSvc},
		{"Müşteri Hizmetleri Uzmanı", "", CustomerSvc},
		{"Customer Service Representative", "", CustomerSvc},
		{"Resepsiyonist", "", CustomerSvc},
		// legal
		{"Avukat", "", Legal},
		{"Stajyer Avukat", "", Legal},
		{"Hukuk Müşaviri", "", Legal},
		{"Legal Counsel", "", Legal},
		{"Compliance Specialist", "", Legal},
		{"Uyum Uzmanı", "", Legal},
		// operations & logistics
		{"Lojistik Uzmanı", "", Operations},
		{"Depo Sorumlusu", "", Operations},
		{"Warehouse Associate", "", Operations},
		{"Tedarik Zinciri Uzmanı", "", Operations},
		{"Supply Chain Analyst", "", Operations},
		{"Satın Alma Uzmanı", "", Operations},
		{"Operasyon Sorumlusu", "", Operations},
		{"Üretim Planlama Uzmanı", "", Operations},
		{"Dış Ticaret Uzmanı", "", Operations},
		// manufacturing & trades
		{"Üretim Operatörü", "", Manufacturing},
		{"CNC Operatörü", "", Manufacturing},
		{"Elektrik Teknisyeni", "", Manufacturing},
		{"Bakım Teknikeri", "", Manufacturing},
		{"Maintenance Technician", "", Manufacturing},
		{"Kaynakçı", "", Manufacturing},
		{"Elektrikçi", "", Manufacturing},
		{"Şoför", "", Manufacturing},
		{"Truck Driver", "", Manufacturing},
		{"Forklift Operatörü", "", Manufacturing},
		{"Üretim Personeli", "", Manufacturing},
		{"Kalite Kontrol Elemanı", "", Manufacturing},
		// hospitality & retail
		{"Mağaza Satış Danışmanı", "", Hospitality},
		{"Satış Danışmanı", "", Hospitality},
		{"Kasiyer", "", Hospitality},
		{"Retail Store Manager", "", Hospitality},
		{"Otel Müdürü", "", Hospitality},
		{"Garson", "", Hospitality},
		{"Aşçı", "", Hospitality},
		{"Aşçı Ustası", "", Hospitality},
		{"Chef de Partie", "", Hospitality},
		{"Barista", "", Hospitality},
		{"Turizm Danışmanı", "", Hospitality},
		// media & creative
		{"Gazeteci", "", Media},
		{"Editör", "", Media},
		{"Muhabir", "", Media},
		{"Fotoğrafçı", "", Media},
		{"Video Editor", "", Media},
		{"Müzik Öğretmeni", "", Education},
		{"Tiyatro Oyuncusu", "", Media},
		{"Çevirmen", "", Media},
		// public & social
		{"Belediye Zabıta Memuru", "", Public},
		{"Sosyal Hizmet Uzmanı", "", Public},
		{"Psikolog", "", Public},
		{"Klinik Psikolog", "", Healthcare},
		{"NGO Program Officer", "", Public},
		{"Dernek Koordinatörü", "", Public},
		// fallbacks
		{"Stajyer", "", Other},
		{"Uzman Yardımcısı", "", Other},
		{"Güvenlik Görevlisi", "", Other},
		{"Stajyer", "Muhasebe", Finance},
	}
	for _, c := range cases {
		if got := FromTitle(c.title, c.dept); got != c.want {
			t.Errorf("FromTitle(%q,%q) = %q, want %q", c.title, c.dept, got, c.want)
		}
	}
}

func TestFromTitleNeverLegacy(t *testing.T) {
	for _, title := range []string{"Business Analyst", "Business Development Manager", "Business Intern", "Specialist"} {
		if got := FromTitle(title, ""); !Valid(got) {
			t.Errorf("FromTitle(%q) = %q, not in All", title, got)
		}
	}
}

func TestValid(t *testing.T) {
	if !Valid("software") || Valid("nonsense") || Valid("") || Valid(Business) {
		t.Fatal("Valid misbehaves")
	}
}

func TestExpandLegacy(t *testing.T) {
	if ExpandLegacy(nil) != nil {
		t.Fatal("nil must stay nil")
	}
	got := ExpandLegacy([]string{"software", "business", "legal"})
	want := []string{"software", Finance, SalesMarket, HRAdmin, Operations, CustomerSvc, Legal}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExpandLegacy = %v, want %v", got, want)
	}
	if got := ExpandLegacy([]string{"data"}); !reflect.DeepEqual(got, []string{"data"}) {
		t.Fatalf("passthrough broke: %v", got)
	}
}
