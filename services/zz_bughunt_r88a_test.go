package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The interview was held, only its result or the file is still to come: no invitation. The
// other position is refused.
func TestR88AInterviewIsOver(t *testing.T) {
	R, I := model.StateRejected, model.StateInterview
	const w = "Hemşire pozisyonu için davet ettiğimiz mülakat görüşmeniz "
	const d = r87aYe + "için teşekkür ederiz, "
	r73aMails(t, r74aMail{
		{"control: thanks", "Hemşire", w + "için teşekkür ederiz." + r87aNo, R},
		{"control: announcement", "Hemşire", w + "tamamlandı, sonuç duyurusu 5 Ocak'ta yapılacaktır." + r87aNo, R},
		{"control: evaluation", "Hemşire", w + "tamamlandı, değerlendirme 5 Ocak'ta yapılacaktır." + r87aNo, R},
		{"control: appointment", "Hemşire", d + "görüşmeniz 5 Ocak'ta saat 14:00'te yapılacaktır." + r87aNo, I},
		{"control: appointment, long", "Hemşire", d + "görüşmeniz 5 Ocak 2027 Salı günü saat 14:00'te hastanemizde yapılacaktır." + r87aNo, I},
		{"control: agreed hour", "Hemşire", d + "görüşmeniz kararlaştırılan saatte hastanemizde yapılacaktır." + r87aNo, I},
		{"result note", "Hemşire", w + "tamamlandı, sonuç bildirimi 5 Ocak'ta yapılacaktır." + r87aNo, R},
		{"results published", "Hemşire", w + "sona erdi, sonuçlar 2 hafta içinde açıklanmış olacaktır." + r87aNo, R},
		{"result by e-mail", "Hemşire", w + "tamamlanmış olup sonuç bildirimi e-posta ile yapılacaktır." + r87aNo, R},
		{"file kept (not a regression)", "Hemşire", w + "tamamlandı, bilgileriniz 6 ay aday havuzumuzda olacaktır." + r87aNo, R},
	})
}

// The same thanks with "kabul edip" or "kabul ederek" instead of "kabul ettiğiniz ve".
func TestR88AAcceptedAnd(t *testing.T) {
	R := model.StateRejected
	const w = "Hemşire pozisyonu için mülakat davetimizi kabul "
	r73aMails(t, r74aMail{
		{"control: ettiğiniz ve", "Hemşire", w + "ettiğiniz ve bizimle görüştüğünüz için teşekkür ederiz." + r87aNo, R},
		{"control: mülakata katıldığınız", "Hemşire", "Hemşire pozisyonu için mülakata katıldığınız için teşekkür ederiz." + r87aNo, R},
		{"control: davet ... bekliyoruz", "Hemşire", w + "edip etmediğinizi cuma gününe kadar bildirmenizi rica ederiz." + r87aNo, model.StateInterview},
		{"edip", "Hemşire", w + "edip bizimle görüştüğünüz için teşekkür ederiz." + r87aNo, R},
		{"ederek", "Hemşire", w + "ederek zaman ayırdığınız için teşekkür ederiz." + r87aNo, R},
	})
}
