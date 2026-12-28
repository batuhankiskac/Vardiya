// file: internal/llm/zz_bughunt_r59c_test.go
package llm

import (
	"context"
	"encoding/json"
	"testing"
)

// JSON Schema counts 4.0 as an integer (the interview feedback asks for scores
// from 1 to 5). It was refused twice, and the paid answer thrown away.
func TestR59CWholeNumberWithADecimalPoint(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","required":["score"],"properties":{"score":{"type":"integer"}}}`)
	for text, ok := range map[string]bool{
		`{"score":4}`:   true,  // control
		`{"score":4.5}`: false, // control
		`{"score":"4"}`: false, // control
		`{"score":4.0}`: true,
	} {
		fp := &fakeProvider{id: "p", native: true, fn: func(int, Request) (Response, error) { return Response{Text: text}, nil }}
		m, _ := newTestManager(t, fp, 1)
		resp, err := m.Run(context.Background(), structuredTask(), Request{User: "x", Schema: schema})
		if (err == nil) != ok {
			t.Errorf("%s: accepted = %v, want %v (%v, %d calls)", text, err == nil, ok, err, fp.calls)
			continue
		}
		var got struct{ Score int }
		if ok {
			if err := json.Unmarshal(resp.JSON, &got); err != nil || got.Score != 4 {
				t.Errorf("%s: read as %d (%v)", text, got.Score, err)
			}
		}
	}
}
