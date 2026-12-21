package llm

import "testing"

// Groq's answer to one posting over the free tier's request size.
func TestBughuntR12ATooLarge(t *testing.T) {
	e := &APIError{Status: 413, Message: "Request too large for model `llama-3.3-70b-versatile` in organization `org` service tier `on_demand` on tokens per minute (TPM): Limit 12000, Requested 15311, please reduce your message size and try again. Need more tokens? Upgrade to Dev Tier today at https://console.groq.com/settings/billing"}
	if f := FaultOf(e); f != FaultItem {
		t.Errorf("413 for one long posting: fault %v, want FaultItem", f)
	}
}
