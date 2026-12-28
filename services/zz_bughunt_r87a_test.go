package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

const (
	r87aNo = " Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı."
	r87aYe = "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz "
)

// The Head Nurse application is refused, the interview for the Nurse position stands.
func TestR87AAppointmentWords(t *testing.T) {
	const d = r87aYe + "için teşekkür ederiz, "
	I, R := model.StateInterview, model.StateRejected
	r73aMails(t, r74aMail{
		{"control date", "Hemşire", d + "görüşmeniz 5 Ocak Salı günü saat 14:00'te yapılacaktır." + r87aNo, I},
		{"control morning", "Hemşire", d + "görüşmeniz 5 Ocak sabahı saat 10:00'da yapılacaktır." + r87aNo, I},
		{"control about it", "Hemşire", d + "görüşmeniz sonrasında size e-posta ile bilgilendirme yapılacaktır." + r87aNo, R},
		{"control was to be", "Hemşire", d + "görüşmeniz 5 Ocak'ta yapılacaktı." + r87aNo, R},
		{"afternoon", "Hemşire", d + "görüşmeniz 5 Ocak öğleden sonra 14:00'te yapılacaktır." + r87aNo, I},
		{"with the manager concerned", "Hemşire", d + "görüşmeniz ilgili birim yöneticimiz ile 5 Ocak'ta yapılacaktır." + r87aNo, I},
		{"agreed hour", "Hemşire", d + "görüşmeniz kararlaştırılan saatte hastanemizde yapılacaktır." + r87aNo, I},
		{"after the holiday", "Hemşire", d + "görüşmeniz bayramdan sonra 5 Ocak'ta yapılacaktır." + r87aNo, I},
		{"assessment centre", "Hemşire", d + "mülakatınız Değerlendirme Merkezimizde 5 Ocak'ta yapılacaktır." + r87aNo, I},
		{"IT manager", "Hemşire", d + "mülakatınız Bilgi İşlem Müdürümüz ile 5 Ocak'ta yapılacaktır." + r87aNo, I},
		{"long: year and place", "Hemşire", d + "görüşmeniz 5 Ocak 2027 Salı günü saat 14:00'te hastanemizde yapılacaktır." + r87aNo, I},
	})
}

// The candidate was thanked for the interview and refused: the refusal must not become an interview.
func TestR87AThanksWords(t *testing.T) {
	R, I := model.StateRejected, model.StateInterview
	const z = "ve zaman ayırdığınız için teşekkür ederiz"
	r73aMails(t, r74aMail{
		{"control thanks", "Hemşire", r87aYe + z + "." + r87aNo, R},
		{"control glad", "Hemşire", r87aYe + "ve hastanemize geldiğiniz için çok memnun olduk." + r87aNo, R},
		{"control two sentences", "Hemşire", r87aYe + z + ". İleride tekrar başvurursanız memnun oluruz." + r87aNo, R},
		{"control request", "Hemşire", r87aYe + "ve uygun saati seçmek için bağlantıya tıklarsanız memnun oluruz." + r87aNo, I},
		{"memnuniyet duyduk", "Hemşire", r87aYe + "ve bize zaman ayırdığınız için memnuniyet duyduk." + r87aNo, R},
		{"mutluluk duyduk", "Hemşire", r87aYe + "ve bizimle görüştüğünüz için mutluluk duyduk." + r87aNo, R},
		{"apply again", "Hemşire", r87aYe + z + ", ileride tekrar başvurursanız memnun oluruz." + r87aNo, R},
		{"survey", "Hemşire", r87aYe + z + ", kısa anketimizi doldurursanız çok memnun oluruz." + r87aNo, R},
		{"understanding", "Hemşire", r87aYe + z + ", anlayışınız için şimdiden teşekkür ederiz." + r87aNo, R},
	})
}

// A request that ends with a polite word of thanks.
func TestR87ARequestWithThanks(t *testing.T) {
	R, I := model.StateRejected, model.StateInterview
	r73aMails(t, r74aMail{
		{"control no thanks", "Hemşire", r87aYe + "ve uygun saati seçmek için bağlantıya tıklayınız." + r87aNo, I},
		{"control thanks for the time", "Hemşire", r87aYe + "ve görüşmek için zaman ayırdığınız için teşekkür ederiz." + r87aNo, R},
		{"click, thank you", "Hemşire", r87aYe + "ve uygun saati seçmek için bağlantıya tıklayınız, teşekkür ederiz." + r87aNo, I},
		{"call us, thank you", "Hemşire", r87aYe + "ve görüşme saatini belirlemek için bizi aramanızı rica eder, teşekkür ederiz." + r87aNo, I},
	})
}

// The interview was held, and something else "olacaktır" or "yapılacaktır".
func TestR87AOtherThingAhead(t *testing.T) {
	R := model.StateRejected
	const w = "Hemşire pozisyonu için davet ettiğimiz mülakat görüşmeniz için teşekkür ederiz"
	r73aMails(t, r74aMail{
		{"control nothing ahead", "Hemşire", w + "." + r87aNo, R},
		{"control saklanacaktır", "Hemşire", w + ", özgeçmişiniz aday havuzumuzda saklanacaktır." + r87aNo, R},
		{"control own sentence", "Hemşire", w + ". Özgeçmişiniz aday havuzumuzda olacaktır." + r87aNo, R},
		{"pool", "Hemşire", w + ", özgeçmişiniz aday havuzumuzda olacaktır." + r87aNo, R},
		{"answer by mail", "Hemşire", w + ", geri dönüş e-posta ile yapılacaktır." + r87aNo, R},
	})
}
