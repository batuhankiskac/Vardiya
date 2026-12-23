package apply

import (
	"context"
	"testing"
)

// A package made again in the other language must not keep the old letter and
// answers when the new ones fail.
func TestBughuntR27AFailedLetterOtherLanguage(t *testing.T) {
	ctx := context.Background()
	r := &r26Fail{okRunner(), map[string]bool{}}
	e, id := newEngine(t, r)
	if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	_, _ = e.SaveLetter(ctx, id, "My own letter.")
	_, _ = e.SaveAnswers(ctx, id, []AnswerEdit{{QWhyCompany, "My own reason."}})
	r.fail["apply_letter"], r.fail["apply_answers"] = true, true
	v, err := e.Generate(ctx, id, "tr", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v.Lang != "tr" || v.Letter.Text != "" {
		t.Errorf("an English letter in the %s package: %q", v.Lang, v.Letter.Text)
	}
	for _, a := range v.Answers {
		if a.Key == QWhyCompany && a.Text != "" {
			t.Errorf("an English answer in the Turkish package: %q", a.Text)
		}
	}
}
