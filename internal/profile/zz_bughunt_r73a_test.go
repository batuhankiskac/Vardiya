package profile

import (
	"strings"
	"testing"
)

const r73aWrite = "Did you write and maintain the documentation?"
const r73aHazir = "Raporları hazırladınız ve düzenlediniz mi?"

type r73aCase struct {
	q, a string
	both bool
}

func r73aRun(t *testing.T, cases []r73aCase) {
	t.Helper()
	for _, c := range cases {
		if got := strings.HasPrefix(AnswersOf(c.q+" → "+c.a), c.q); got != c.both {
			t.Errorf("%q answered %q confirms the whole question: %v, want %v", c.q, c.a, got, c.both)
		}
	}
}

// The second verb was done by somebody the list of persons does not know. Right at 979f7f0.
func TestR73AOtherPersonNotOnTheList(t *testing.T) {
	r73aRun(t, []r73aCase{
		{r73aWrite, "Yes, I wrote it and the client maintained it.", false},
		{r73aWrite, "Yes, I wrote it and the developers maintained it.", false},
		{r73aWrite, "Yes, I wrote it and my mentor maintained it.", false},
		{r73aWrite, "Yes, I wrote it and a student maintained it.", false},
		{r73aWrite, "Yes, I wrote it. My brother maintained it.", false},
		{r73aWrite, "Yes, I wrote it, the store owner maintained it.", false},
		// controls
		{r73aWrite, "Yes, I wrote it and my colleague maintained it.", false},
		{r73aWrite, "Yes, I wrote it and still maintain it.", true},
		{r73aWrite, "Yes, every month I wrote and maintained it.", true},
		{r73aWrite, "Yes, I wrote it for my manager and maintained it.", true},
	})
}

// Turkish: somebody else did the second thing, and a later clause about a third one is
// the user's. Right at 979f7f0.
func TestR73ATurkishLaterClause(t *testing.T) {
	r73aRun(t, []r73aCase{
		{r73aHazir, "Evet, hazırladım, müdürüm düzenlerken ben not aldım.", false},
		{r73aHazir, "Evet, hazırladım, düzenleyen Ayşe'ydi, sunmak benim işimdi.", false},
		{r73aHazir, "Evet, hazırladım, düzenlemeyi Ayşe yaptı, sunum bendeydi.", false},
		{r73aHazir, "Evet, hazırladım, düzenleme Ayşe'nin işiydi, sunum benim görevimdi.", false},
		// controls
		{r73aHazir, "Evet, hazırladım, düzenlemek arkadaşımın işiydi.", false},
		{r73aHazir, "Evet, hazırladım, Ayşe düzenledi.", false},
		{r73aHazir, "Evet, hazırlayan ve düzenleyen bendim.", true},
		{r73aHazir, "Evet, hazırlayıp düzenledim.", true},
	})
}

// "it" and "this" as the object after a verb without a subject. Right at 979f7f0.
func TestR73AItAsObject(t *testing.T) {
	sub := "Did you prepare and submit the monthly reports?"
	r73aRun(t, []r73aCase{
		{r73aWrite, "Yes, wrote it and maintained it.", true},
		{r73aWrite, "Yes, I wrote it, reviewed it and maintained it.", true},
		{sub, "Yes, prepared this in Excel and submitted it.", true},
		// controls
		{r73aWrite, "Yes, wrote them and maintained them.", true},
		{r73aWrite, "Yes, I wrote it and maintained it.", true},
		{r73aWrite, "Yes, I wrote it, my colleague reviewed it and maintained it.", false},
		{r73aWrite, "Yes, I wrote it, it was maintained by my colleague.", false},
	})
}

// Turkish: the other person is not the subject ("with my team", "for my manager"), or the
// possessive is in the noun ("görevimdi"). Right at 979f7f0.
func TestR73ATurkishOwnWork(t *testing.T) {
	r73aRun(t, []r73aCase{
		{r73aHazir, "Evet, hazırlayıp ekibimle birlikte düzenledim.", true},
		{r73aHazir, "Evet, hazırlayıp müdürüm için düzenledim.", true},
		{r73aHazir, "Evet, hazırlamak ve düzenlemek görevimdi.", true},
		// controls
		{r73aHazir, "Evet, hazırlamak ve düzenlemek benim görevimdi.", true},
		{r73aHazir, "Evet, ekibimle hazırlayıp düzenledim.", true},
		{r73aHazir, "Evet, arkadaşım hazırlayıp gönderdi, ben düzenledim.", false},
	})
}
