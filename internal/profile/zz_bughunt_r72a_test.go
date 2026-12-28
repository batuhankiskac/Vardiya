package profile

import (
	"strings"
	"testing"
)

const r72aWrite = "Did you write and maintain the documentation?"
const r72aHazir = "Raporları hazırladınız ve düzenlediniz mi?"

func r72aCheck(t *testing.T, q, a string, both bool) {
	t.Helper()
	if got := strings.HasPrefix(AnswersOf(q+" → "+a), q); got != both {
		t.Errorf("%q answered %q confirms the whole question: %v, want %v", q, a, got, both)
	}
}

// The second verb was done by the other person named before "and", a comma or "then". Right at ff4c16d.
func TestR72AColleagueBeforeTheClauseCut(t *testing.T) {
	for _, c := range []struct {
		q, a string
		both bool
	}{
		{r72aWrite, "Yes, I wrote it and my colleague reviewed and maintained it.", false},
		{r72aWrite, "Yes, I wrote it and my colleague, Ahmet, maintained it.", false},
		{r72aWrite, "Yes, I wrote it and he then maintained it.", false},
		{r72aWrite, "Yes, I wrote it and my team lead checked and maintained it.", false},
		{r72aWrite, "Yes, I wrote it and my colleague maintained it.", false},
		{r72aWrite, "Yes, I wrote it, my colleague maintained it.", false},
		{r72aWrite, "Yes, I wrote it and ahmet maintained it.", false},
		{r72aWrite, "Yes, I wrote it. My manager helped me and maintained it.", false},
		{r72aWrite, "Yes, I wrote it for my manager and maintained it.", true},
		{r72aWrite, "Yes, I wrote it with my team and maintained it.", true},
		{r72aWrite, "Yes, my manager and I wrote and maintained it.", true},
		{r72aWrite, "Yes, I wrote and maintained it.", true},
	} {
		r72aCheck(t, c.q, c.a, c.both)
	}
}

// Plain confirmations of both verbs, all accepted at ff4c16d, are refused.
func TestR72APlainYesToBoth(t *testing.T) {
	sub := "Did you prepare and submit the monthly reports?"
	for _, c := range [][2]string{
		{sub, "Yes, I prepared and submitted them by the 5th of every month."},
		{sub, "Yes, I prepared and submitted them by the deadline."},
		{r72aWrite, "Yes, I was responsible for writing and maintaining it."},
		{r72aWrite, "Yes, I wrote it and I still maintain it."},
		{r72aWrite, "Yes, I wrote it and still maintain it."},
		{r72aWrite, "Yes, I've been writing and maintaining it for two years."},
		{sub, "Yes, I prepared & submitted them."},
		{sub, "Yes, every month I prepared and submitted them."},
		{sub, "Yes, preparing and submitting them was my job."},
		{sub, "Yes, my job was to prepare and submit them."},
		{r72aHazir, "Evet, raporları hazırlıyor ve düzenliyordum."},
		{r72aHazir, "Evet, her ay hazırlar ve düzenlerdim."},
		{r72aHazir, "Evet, hazırlayan ve düzenleyen bendim."},
		{r72aHazir, "Evet, hazırlama ve düzenleme işi bendeydi."},
		{r72aHazir, "Evet, hazırlayarak düzenledim."},
		// controls
		{sub, "Yes, I prepared and submitted them."},
		{r72aHazir, "Evet, hazırladım ve düzenledim."},
		{r72aHazir, "Evet, hazırlıyordum ve düzenliyordum."},
	} {
		r72aCheck(t, c[0], c[1], true)
	}
}

// Left over from R71A-2: somebody else did the second thing. Also wrong at ff4c16d.
func TestR72AStillAnotherPerson(t *testing.T) {
	for _, c := range []struct {
		q, a string
		both bool
	}{
		{r72aWrite, "Yes, I wrote it. Maintained by Ahmet.", false},
		{r72aHazir, "Evet, hazırladım, düzenlemek arkadaşımın işiydi.", false},
		// controls
		{r72aWrite, "Yes, I wrote it, maintained by my colleague.", false},
		{r72aHazir, "Evet, hazırladım, arkadaşım düzenledi.", false},
		{r72aHazir, "Evet, hazırladım ve düzenledim.", true},
		{r72aHazir, "Evet, arkadaşım hazırlayıp gönderdi, ben düzenledim.", false},
		{r72aHazir, "Evet, arkadaşım hazırlıyor ve ben düzenliyordum.", false},
		{r72aHazir, "Evet, raporları hazırlayıp düzenledim.", true},
	} {
		r72aCheck(t, c.q, c.a, c.both)
	}
}
