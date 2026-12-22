package emailimport

import "testing"

// A mail that says how an invitation or offer may come about is no invitation:
// it goes to other candidates, depends on a decision or is a stage in a list.
func TestBughuntR21APossibleInvitation(t *testing.T) {
	r19aCheck(t, [][3]string{
		{"none", "Thanks for your interest", "We appreciate the time you've invested in applying. Should we wish to proceed with your application, we will be in contact to arrange a first interview."},
		{"none", "Your application for Policy Officer", "Thank you for your application for Policy Officer. Candidates who are shortlisted will be invited to interview in the week beginning 9 March."},
		{"received", "Thank you for applying", "Thank you for your application to the role. We expect to finish reviewing next week, after which we will let you know if we would like to invite you to an interview."},
		{"received", "Welcome to the careers portal", "Thank you for applying for Trainee Buyer. If you are invited to interview, you will receive an email with a link to book your slot."},
		{"none", "Staj başvurun", "Programımıza başvurduğun için teşekkür ederiz. İlk değerlendirmenin ardından uygun adaylara video mülakat linki göndereceğiz."},
		{"none", "Yeni Mezun Programı", "Program aşamaları: online test, video mülakat, değerlendirme merkezi ve iş teklifi. Sonraki aşamaya geçen adaylarımızı şubatta bilgilendireceğiz."},
		{"received", "Başvurunuz hakkında", "Başvurunuz kaydedilmiştir. Değerlendirme süreci sonunda teklif sunulacak adaylar telefonla bilgilendirilecektir."},
		// ... but these are for the reader.
		{"interview", "Interview", "If you are available on Thursday, we would like to invite you to an interview."},
		{"interview", "Mülakat", "Adaylarımız arasından sizi mülakata davet ediyoruz."},
	})
}

// The job went to somebody else, in words other than "aday".
func TestBughuntR21AOfferToSomebodyElse(t *testing.T) {
	r19aCheck(t, [][3]string{
		{"rejected", "Mülakat sonucunuz", "İkinci görüşmenin ardından kararımızı paylaşmak istedim. Pozisyon için başka bir arkadaşımıza teklif yaptık ve kendisi kabul etti."},
	})
}

// "Unfortunately" about the day or beside an invitation is no rejection.
func TestBughuntR21AUnfortunateDay(t *testing.T) {
	r19aCheck(t, [][3]string{
		{"interview", "Branş görüşmesi", "Başvurunuzla ilgili olarak sizi 5 Mayıs saat 13.00'te branş görüşmesine davet ediyoruz. Maalesef farklı bir tarih sunamıyoruz."},
		{"none", "Your interview on Thursday", "Hi Robin, unfortunately our analyst can't make Thursday any more. Can we find another time?"},
		{"none", "Mülakat", "Maalesef yarınki mülakata katılamayacağım. Başka bir gün belirleyelim mi?"},
		{"none", "Background check", "Our partner will contact you about a background check, as part of the process. Unfortunately this can take up to two weeks."},
		{"rejected", "Interview", "Thank you for the interview on Friday. Unfortunately, today we decided to give the position to someone else."},
	})
}

// Everyday rejections and invitations that gave no outcome, "sen" forms included.
func TestBughuntR21APlainOutcomes(t *testing.T) {
	r19aCheck(t, [][3]string{
		{"rejected", "Your application", "After reviewing your application, we have made the decision to not move forward at this time."},
		{"rejected", "Follow up", "We've decided to move ahead with a candidate whose experience is a closer match."},
		{"rejected", "Update on your status", "The position of Field Technician has been filled. We appreciate the time you took to apply."},
		{"rejected", "Your candidacy", "The hiring manager feels that your experience is not the right fit for this role."},
		{"rejected", "Position no longer available", "Due to changes in our business, we have cancelled this vacancy."},
		{"rejected", "Başvurunun sonucu", "Yaptığın başvuru Yıldız Tekstil tarafından olumsuz değerlendirildi."},
		{"rejected", "Başvurun", "Başvurunu değerlendirdik fakat bu aşamada seninle devam etmeme kararı aldık."},
		{"rejected", "Ret bilgilendirmesi", "Başvurunuz değerlendirilmiş olup kontenjan yetersizliği nedeniyle kabul edilememiştir."},
		{"rejected", "İş başvurunuz", "Şu an için firmamızda size uygun açık pozisyon bulunmamaktadır."},
		{"rejected", "İş Analisti rolü", "Önceliklerimiz değişti ve bu pozisyonu iptal ettik."},
		{"interview", "Görüşme", "Başvurunuz üzerine sizinle yüz yüze görüşmek isteriz. Yarın 14:00'te gelebilir misiniz?"},
		{"interview", "Tanışalım", "Seninle kısa bir tanışma görüşmesi yapmak isteriz. Linkten bir saat seçebilirsin."},
		{"interview", "Phone screen", "I reviewed your application. I'd love to set up a 30-minute call to tell you more about the role."},
		{"offer", "Teaching Assistant post", "Thank you for attending the interview yesterday. We would like to offer you the post of Teaching Assistant."},
	})
}

// The wide rules above must not read these as a decision.
func TestBughuntR21ANoDecision(t *testing.T) {
	r19aCheck(t, [][3]string{
		{"received", "Application received", "Thank you for applying. We have closed the role to new applications and will now review yours."},
		{"received", "Application received", "Thank you for applying. The position has not yet been filled and we are still reviewing candidates."},
		{"received", "Başvurunuz alındı", "Başvurunuz alınmıştır. Olumlu ya da olumsuz mutlaka dönüş yapacağız."},
		{"none", "Eksik belge", "Transkriptiniz olmadan başvurunuzu değerlendiremiyoruz. Lütfen en kısa sürede iletin."},
		{"none", "Görüşme", "Bugün sizi aradık ancak size ulaşamadık. Yarın tekrar deneyeceğiz."},
		{"none", "Memnuniyet", "Mülakat süreciniz hakkında sizinle kısa bir geri bildirim görüşmesi yapmak isteriz."},
		{"interview", "Another role", "The Junior Accountant position has been filled, but we would like to invite you to an interview for Accounts Assistant."},
		{"rejected", "Başvurunuz", "Bu pozisyon için sizinle ilerleyemiyoruz. İleride sizinle tekrar görüşmek isteriz."},
	})
}
