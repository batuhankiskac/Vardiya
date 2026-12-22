package quality

import "testing"

func TestBughuntR7AFeeIsAsked(t *testing.T) {
	for _, d := range []string{
		"Adaylardan 500 TL kayıt ücreti alınmaktadır.",
		"İşe başlamadan önce kayıt ücreti talep edilmektedir.",
		"Eğitim ücreti adaylardan talep edilmektedir.",
		"Şirketimize 750 TL kayıt ücreti ödenmesi gerekmektedir.",
		"Firmamıza depozito ödemeniz gerekir.",
		"Kayıt ücreti peşin alınmakta olup iade edilmez.",
		"Pay a small registration fee of $50. We do not require experience.",
		"A registration fee of $50 is needed, we do not require experience.",
	} {
		if _, ok := suspicious(Job{Title: "Ofis Elemanı", Company: "X", Description: d}); !ok {
			t.Errorf("not flagged: %s", d)
		}
	}
}

func TestBughuntR7AFeeIsNotAsked(t *testing.T) {
	for _, d := range []string{
		"Kayıt ücreti yoktur.",
		"Adaylarımızdan hiçbir şekilde kayıt ücreti istenmez.",
		"Eğitim ücreti şirketimiz tarafından karşılanır.",
		"There is no application fee.",
		"We will never ask candidates for a registration fee.",
		"Acme does not ask for any application fee.",
	} {
		if f, ok := suspicious(Job{Title: "Ofis Elemanı", Company: "X", Description: d}); ok {
			t.Errorf("flagged: %s %v", d, f)
		}
	}
}
