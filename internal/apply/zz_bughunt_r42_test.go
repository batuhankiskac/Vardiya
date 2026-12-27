package apply

import "testing"

func TestR42KeepsAnswersNoLongerAsked(t *testing.T) {
	got := keepWritten([]AnswerItem{{Key: "a", Text: "x"}}, []AnswerItem{{Key: "b", Text: "mine", Source: SourceUser}, {Key: "c", Text: "drafted"}})
	if len(got) != 2 || got[1].Key != "b" {
		t.Errorf("got %+v, want the fresh answer and the user's own", got)
	}
}
