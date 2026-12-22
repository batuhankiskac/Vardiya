package llm

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/shared"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// OpenAICompat talks to any OpenAI-compatible chat completions endpoint
// (OpenAI, Mistral, OpenRouter, NIM, Gemini, DeepSeek, Groq, Ollama, LM
// Studio ...) through the official SDK with a configurable BaseURL.
type OpenAICompat struct {
	PID        string
	Preset     string // preset id, "" for custom endpoints
	BaseURL    string
	APIKey     string
	StructMode string // StructSchema | StructJSONObject | StructPrompt
	HTTPClient *http.Client

	client openai.Client
}

// NewOpenAICompat builds the adapter. Plain HTTP is only allowed for
// loopback hosts (local Ollama / LM Studio); the SDK refuses it otherwise.
func NewOpenAICompat(id, preset, baseURL, apiKey, structMode string) (*OpenAICompat, error) {
	if baseURL == "" {
		return nil, errors.New("base URL is empty")
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("bad base URL %q", baseURL)
	}
	if structMode == "" {
		structMode = StructSchema
	}
	a := &OpenAICompat{PID: id, Preset: preset, BaseURL: baseURL, APIKey: apiKey, StructMode: structMode}
	// Gateways such as OpenCode Go and Kimi Code ask clients to identify
	// themselves instead of sending a generic SDK User-Agent.
	opts := []option.RequestOption{option.WithBaseURL(baseURL), option.WithMaxRetries(0), option.WithHeader("User-Agent", UserAgent)}
	if apiKey != "" {
		opts = append(opts, option.WithAPIKey(apiKey))
	} else {
		// Keyless local servers: the SDK still sends a bearer header.
		opts = append(opts, option.WithAPIKey("none"))
	}
	if u.Scheme == "http" {
		opts = append(opts, option.WithUnsafeAllowHTTP())
	}
	a.client = openai.NewClient(opts...)
	return a, nil
}

func (a *OpenAICompat) ID() string         { return a.PID }
func (a *OpenAICompat) Kind() Kind         { return KindOpenAI }
func (a *OpenAICompat) NativeSchema() bool { return a.StructMode == StructSchema }

// reNoTemperature matches OpenAI reasoning models that reject temperature
// (o-series, gpt-5 and later); omitting it is harmless for the others.
var reNoTemperature = regexp.MustCompile(`^(o\d|gpt-([5-9]|\d\d))`)

func (a *OpenAICompat) Complete(ctx context.Context, r Request) (Response, error) {
	resp, err := a.complete(ctx, r, a.StructMode)
	var ae *APIError
	if err != nil && len(r.Schema) > 0 && a.StructMode != StructPrompt && errors.As(err, &ae) && (ae.Status == 400 || ae.Status == 422) {
		// The endpoint or model does not accept response_format: fall back to
		// instructions in the prompt once. The Manager validates the result.
		r2 := r
		r2.User = r.User + "\n\n" + SchemaInstruction(r.Schema)
		r2.Schema = nil
		resp, err = a.complete(ctx, r2, StructPrompt)
		if err == nil {
			resp.Text = strings.TrimSpace(resp.Text)
		}
	}
	return resp, err
}

func (a *OpenAICompat) complete(ctx context.Context, r Request, mode string) (Response, error) {
	if r.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.Timeout)
		defer cancel()
	}
	msgs := []openai.ChatCompletionMessageParamUnion{}
	if r.System != "" {
		msgs = append(msgs, openai.SystemMessage(r.System))
	}
	msgs = append(msgs, openai.UserMessage(r.User))
	p := openai.ChatCompletionNewParams{Model: shared.ChatModel(r.Model), Messages: msgs}
	if r.MaxTokens > 0 {
		if a.Preset == "openai" {
			p.MaxCompletionTokens = openai.Int(int64(r.MaxTokens))
		} else {
			p.MaxTokens = openai.Int(int64(r.MaxTokens))
		}
	}
	if r.Temperature != nil && !(a.Preset == "openai" && reNoTemperature.MatchString(r.Model)) {
		p.Temperature = openai.Float(*r.Temperature)
	}
	if len(r.Schema) > 0 {
		switch mode {
		case StructSchema:
			var sch any
			if err := json.Unmarshal(r.Schema, &sch); err != nil {
				return Response{}, Permanent(fmt.Errorf("bad schema: %w", err))
			}
			name := r.SchemaName
			if name == "" {
				name = "result"
			}
			js := shared.ResponseFormatJSONSchemaJSONSchemaParam{Name: name, Schema: sch}
			if a.Preset == "openai" {
				js.Strict = openai.Bool(true)
			}
			p.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{
				OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{JSONSchema: js},
			}
		case StructJSONObject:
			// json_object providers (DeepSeek) require the word "json" and an
			// example in the prompt; the Manager's instruction provides both.
			p.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{
				OfJSONObject: &shared.ResponseFormatJSONObjectParam{},
			}
		}
	}
	start := time.Now()
	var opts []option.RequestOption
	if a.HTTPClient != nil {
		opts = append(opts, option.WithHTTPClient(a.HTTPClient))
	}
	if strings.HasPrefix(a.Preset, "opencode_") {
		// OpenCode asks for a stable id per conversation; every call here is
		// its own one-shot conversation.
		opts = append(opts, option.WithHeader("x-opencode-session", newSessionID()))
	}
	res, err := a.client.Chat.Completions.New(ctx, p, opts...)
	if err != nil {
		return Response{}, wrapSDKError(err)
	}
	if len(res.Choices) == 0 {
		return Response{}, errors.New("empty choices in response")
	}
	out := Response{
		Text:     res.Choices[0].Message.Content,
		Provider: a.PID,
		Model:    firstNonEmpty(res.Model, r.Model),
		Duration: time.Since(start),
		Usage: Usage{
			In: int(res.Usage.PromptTokens), Out: int(res.Usage.CompletionTokens),
			CachedIn: int(res.Usage.PromptTokensDetails.CachedTokens),
		},
	}
	if refusal := strings.TrimSpace(res.Choices[0].Message.Refusal); refusal != "" && strings.TrimSpace(out.Text) == "" {
		return out, PermanentItem(i18n.NewError("llm.err.refused", clip(refusal, 300)))
	}
	out.Truncated = res.Choices[0].FinishReason == "length"
	if strings.TrimSpace(out.Text) == "" && !out.Truncated {
		// DeepSeek JSON mode occasionally returns an empty body: retryable.
		return out, errors.New("empty completion")
	}
	return out, nil
}

// Embed calls /embeddings (supported by OpenAI, Mistral, Gemini, Ollama...).
func (a *OpenAICompat) Embed(ctx context.Context, model string, in []string) ([][]float32, error) {
	res, err := a.client.Embeddings.New(ctx, openai.EmbeddingNewParams{
		Model: openai.EmbeddingModel(model),
		Input: openai.EmbeddingNewParamsInputUnion{OfArrayOfStrings: in},
	})
	if err != nil {
		return nil, wrapSDKError(err)
	}
	out := make([][]float32, len(res.Data))
	for i, d := range res.Data {
		fl := d.Embedding.AsFloatArray()
		v := make([]float32, len(fl))
		for k, f := range fl {
			v[k] = float32(f)
		}
		out[i] = v
	}
	return out, nil
}

// UserAgent identifies Vardiya to OpenAI-compatible endpoints.
const UserAgent = "Vardiya (desktop job-search app)"

func newSessionID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return "vardiya-" + hex.EncodeToString(b[:])
}

// wrapSDKError converts SDK errors into APIError (status + Retry-After) and
// leaves other errors (network, context) untouched.
func wrapSDKError(err error) error {
	var oe *openai.Error
	if errors.As(err, &oe) {
		ae := &APIError{Status: oe.StatusCode, Message: oe.Message}
		if ae.Message == "" && oe.Response != nil && oe.Response.Body != nil {
			// Gemini wraps the error in an array, which the SDK does not read.
			raw, _ := io.ReadAll(io.LimitReader(oe.Response.Body, 500))
			ae.Message = strings.Join(strings.Fields(string(raw)), " ")
		}
		if oe.Response != nil {
			ae.RetryAfter = parseRetryAfter(oe.Response.Header)
		}
		return ae
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return fmt.Errorf("timeout: %w", err)
	}
	return err
}

func parseRetryAfter(h http.Header) time.Duration {
	v := h.Get("Retry-After")
	if v == "" {
		return 0
	}
	if n, err := strconv.Atoi(v); err == nil {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return time.Until(t)
	}
	return 0
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

// SchemaInstruction is appended to prompts when the provider cannot enforce
// a schema natively (or only supports json_object).
func SchemaInstruction(schema json.RawMessage) string {
	return "Respond with ONLY a single JSON object (no markdown fences, no commentary) that conforms to this JSON Schema:\n" + string(schema)
}
