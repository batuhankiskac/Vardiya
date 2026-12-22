package emailimport

import "testing"

func r18aCheck(t *testing.T, want ResponseKind, cases ...[2]string) {
	t.Helper()
	for _, c := range cases {
		r, ok := ClassifyResponse(Message{Subject: c[0], Text: c[1], From: "hr@acme.com"})
		if !ok {
			r.Kind = ""
		}
		if r.Kind != want {
			t.Errorf("got %q, want %q: %s", r.Kind, want, c[1])
		}
	}
}

// Regression of EM-43: "after", "may" and "could" anywhere in the sentence.
func TestBughuntR18AOfferToOtherAfterConsideration(t *testing.T) {
	const s = "Your application at Acme"
	r18aCheck(t, ResponseRejected,
		[2]string{s, "After careful consideration, we will offer the position to another candidate."},
		[2]string{s, "After careful consideration we will offer the role to someone else. We wish you the best."},
		[2]string{s, "We will offer the position to another candidate, but we may contact you in the future."},
		[2]string{s, "We hoped you could join us, but we will offer the role to another candidate."},
	)
}

// Regression of EM-44: general notes that also say "başvurunuz", "sizinle", "size".
func TestBughuntR18ANotEveryoneAddressed(t *testing.T) {
	const s = "Başvurunuz hakkında"
	r18aCheck(t, ResponseReceived,
		[2]string{s, "Başvurunuz alındı. Maalesef tüm adaylara dönüş yapamıyoruz, ancak profiliniz uygun olursa sizi arayacağız."},
		[2]string{s, "Başvurunuz alındı. Tüm adayları mülakata davet edemiyoruz, sizinle 2 hafta içinde iletişime geçeceğiz."},
	)
	r18aCheck(t, "", [2]string{s, "Başvurunuz için teşekkür ederiz, maalesef tüm adaylara tek tek geri dönüş yapamıyoruz."})
	r18aCheck(t, ResponseInterview, [2]string{"Mülakat daveti", "Sizi mülakata davet etmek istiyoruz. Maalesef her adaya farklı saat sunamıyoruz, size salı 14:00 uygun mu?"})
}

// Regression of EM-45: "adayları da" earlier in the sentence.
func TestBughuntR18AOtherCandidatesToo(t *testing.T) {
	const s = "Başvurunuz hakkında"
	r18aCheck(t, ResponseRejected,
		[2]string{s, "Diğer adayları da değerlendirdikten sonra teklifi başka bir adaya yaptık."},
		[2]string{s, "Bu süreçte diğer adaylar da çok güçlüydü ve teklifimizi başka bir adaya ilettik."},
	)
}
