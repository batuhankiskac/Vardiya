package match

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

// One posting is too large for the provider's plan (Groq: HTTP 413 with a link
// to the billing page); the others must still be scored.
func TestBughuntR12AOneTooLargePosting(t *testing.T) {
	e := newEnv(t)
	e.eng.Workers = 1
	n := 0
	e.prov.fn = func(user string) (string, error) {
		if n++; n == 1 {
			return "", &llm.APIError{Status: 413, Message: "Request too large for model on tokens per minute (TPM): Limit 12000, Requested 15311, please reduce your message size and try again. Need more tokens? Upgrade to Dev Tier today at https://console.groq.com/settings/billing"}
		}
		return answer(user)
	}
	res, err := e.eng.Execute(context.Background(), RunRequest{IDs: e.ids[:3], Selected: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Aborted || res.Ranked != 2 {
		t.Errorf("one large posting stopped the batch: ranked %d of the 2 others, aborted %v", res.Ranked, res.Aborted)
	}
}
