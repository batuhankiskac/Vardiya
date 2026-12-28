package profile

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

const r71aWrite = "Did you write and maintain the documentation?"
const r71aYaz = "Dokümanları yazdınız ve güncellediniz mi?"

// AnswersOf puts the question before a confirmed answer: its words count as the user's.
func r71aCheck(t *testing.T, q, a string, both bool) {
	t.Helper()
	if got := strings.HasPrefix(AnswersOf(q+" → "+a), q); got != both {
		t.Errorf("%q answered %q confirms the whole question: %v, want %v", q, a, got, both)
	}
}

// Round 71, reviewer A. The second thing was done by another person. Since irregular and
// short verbs are found, such an answer names both verbs and is taken as a yes to both.
func TestR71AAnotherPersonDidTheSecond(t *testing.T) {
	for _, c := range []struct {
		q, a string
		both bool
	}{
		{r71aWrite, "Yes, I wrote it, my colleague maintained it.", false},
		{r71aWrite, "Yes, I wrote it and it was maintained by my colleague.", false},
		{r71aWrite, "Yes, I wrote it and Ahmet maintained it.", false},
		{"Did you lead and train the team?", "Yes, I led it, my manager trained the team.", false},
		{r71aYaz, "Evet, ben yazdım, arkadaşım güncelledi.", false},
		{r71aYaz, "Evet, ben yazdım, güncellemesini arkadaşım yaptı.", false},
		{r71aWrite, "Yes, I wrote it, maintained by my colleague.", false},
		// controls
		{r71aWrite, "Yes, I wrote it and my colleague maintained it.", false},
		{r71aWrite, "Yes, I wrote it.", false},
		{r71aWrite, "Yes, I wrote and maintained it.", true},
		{r71aWrite, "Yes", true},
		{r71aYaz, "Evet, ben yazdım ve güncelledim.", true},
		{r71aYaz, "Evet", true},
	} {
		r71aCheck(t, c.q, c.a, c.both)
	}
}

// Plain confirmations of both verbs that round 69 accepted are refused.
func TestR71APlainYesToBothVerbs(t *testing.T) {
	for _, c := range [][2]string{
		{"Did you plan and win tenders?", "Yes, I planned and won tenders."},
		{"Did you prepare and rewrite the guide?", "Yes, I prepared and rewrote the guide."},
		{"Did you copy and file documents?", "Yes, I copied and filed them."},
		{"Raporları hazırladınız ve sundunuz mu?", "Evet, hazırlamıştım ve sunmuştum."},
		{"Raporları hazırladınız ve sundunuz mu?", "Evet, hazırlardım ve sunardım."},
		{"Did you recruit and train staff?", "Yes, I recruited and trained them while my manager was on leave."},
		// controls
		{"Did you lead and coach the team?", "Yes, I led and coached the team."},
		{"Did you build and ship the app?", "Yes, I built and shipped it."},
		{"Raporları hazırladınız ve sundunuz mu?", "Evet, hazırladım ve sundum."},
	} {
		r71aCheck(t, c[0], c[1], true)
	}
}

// A second CV in the other language offers a language of the profile again as a new one.
func TestR71AImportOtherNameOfALanguage(t *testing.T) {
	for _, c := range []struct {
		has, cv string
		dup     bool
	}{
		{"Çince", "Mandarin", true}, {"Farsça", "Farsi", true}, {"Slovence", "Slovene", true},
		{"Felemenkçe", "Hollandaca", true}, {"Farsça", "Persian", true}, {"Çince", "Korean", false}, // controls
	} {
		answer := fmt.Sprintf(`{"languages":[{"language":%q,"level":"B2","quote":"%s B2"}]}`, c.cv, c.cv)
		p, err := ProposeFromCV(context.Background(), fakeRunner{answer}, &Profile{Languages: []Language{{ID: "x", Language: c.has, Level: "B2"}}}, strings.Repeat("Ayşe Örnek, accountant in Ankara with experience in reports.\n", 8)+"Languages\n"+c.cv+" B2\n")
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, ch := range p.Changes {
			if ch.Section == "languages" {
				n++
				if ch.Duplicate != c.dup {
					t.Errorf("profile %s, CV %s: duplicate = %v, want %v", c.has, c.cv, ch.Duplicate, c.dup)
				}
			}
		}
		if n != 1 {
			t.Fatalf("setup: %d languages for %s (dropped %d)", n, c.cv, p.Dropped)
		}
	}
}
