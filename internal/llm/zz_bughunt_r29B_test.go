package llm

import "testing"

// Several providers answer a model they do not know, or no longer offer, with
// HTTP 400: every posting would fail, so none of them is to blame.
func TestBughuntR29BUnknownModelIsNotTheItemsFault(t *testing.T) {
	for _, tc := range []struct {
		msg  string
		want Fault
	}{
		{"Model Not Exist", FaultRejected},
		{`{"object":"error","message":"Invalid model: mistral-smal-latest","type":"invalid_model","param":null,"code":"1500"}`, FaultRejected},
		{"openai/gpt-0 is not a valid model ID", FaultRejected},
		{"The model `llama3-70b-8192` has been decommissioned and is no longer supported.", FaultRejected},
		{"Unknown Model, please check the model code.", FaultRejected},
		{"The model grok-0 does not exist or your team does not have access to it.", FaultRejected},
		{"The requested model 'a/b' is not supported by any provider you have enabled.", FaultRejected},
		{"you must provide a model parameter", FaultRejected},
		{"model is required", FaultRejected},

		{"This model's maximum context length is 8192 tokens. However, your messages resulted in 9000 tokens.", FaultItem},
		{"This model does not support response_format json_schema.", FaultItem},
		{"Failed to generate JSON: invalid model output, see failed_generation.", FaultItem},
		{"The response was filtered: the prompt triggered the content policy of the model.", FaultItem},
		{"Invalid schema: property 'model' not listed in required.", FaultItem},
	} {
		if got := FaultOf(&APIError{Status: 400, Message: tc.msg}); got != tc.want {
			t.Errorf("%q: fault %d, want %d", tc.msg, got, tc.want)
		}
	}
	if got := FaultOf(&APIError{Status: 422, Message: "Invalid model: x"}); got != FaultItem {
		t.Errorf("422: fault %d", got)
	}
}
