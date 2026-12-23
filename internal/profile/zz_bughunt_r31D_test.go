package profile

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
)

type r31dRunner string

func (r r31dRunner) Run(context.Context, llm.Task, llm.Request) (llm.Response, error) {
	return llm.Response{Text: string(r), JSON: json.RawMessage(r)}, nil
}

// The CV review showed "2023-09–devam" in the English UI.
func TestBughuntR31DImportOngoingDateFollowsLanguage(t *testing.T) {
	prev := i18n.Current()
	defer i18n.SetCurrent(prev)
	cv := "Education\nExample University, Computer Engineering, 2023-09 - present\n" + strings.Repeat("Worked on small tools and reports.\n", 6)
	ans := r31dRunner(`{"education":[{"school":"Example University","field":"Computer Engineering","start":"2023-09","quote":"Example University, Computer Engineering"}]}`)
	for lang, want := range map[string]string{i18n.EN: "2023-09–present", i18n.TR: "2023-09–devam"} {
		i18n.SetCurrent(lang)
		p, err := ProposeFromCV(context.Background(), ans, &Profile{}, cv)
		if err != nil || len(p.Changes) == 0 {
			t.Fatalf("%s: %v %+v", lang, err, p)
		}
		if got := strings.Join(p.Changes[0].Lines, "|"); !strings.Contains(got, want) {
			t.Errorf("%s: lines %q, want %q", lang, got, want)
		}
	}
}
