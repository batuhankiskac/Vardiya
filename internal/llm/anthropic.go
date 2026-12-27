package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	anthropic "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// Anthropic is the native Messages API adapter. Structured output uses
// output_config.format (json_schema).
type Anthropic struct {
	PID        string
	BaseURL    string // optional override (tests, proxies)
	APIKey     string
	HTTPClient *http.Client

	client anthropic.Client
}

// NewAnthropic builds the adapter; an empty baseURL uses the public API.
func NewAnthropic(id, baseURL, apiKey string) *Anthropic {
	a := &Anthropic{PID: id, BaseURL: baseURL, APIKey: apiKey}
	// The key goes into the documented x-api-key header by hand: the SDK's
	// WithAPIKey would send it as an OAuth-style bearer token, and its
	// credential discovery would also pick up ANTHROPIC_API_KEY from the
	// environment, which must not decide which key is used.
	opts := []option.RequestOption{option.WithoutEnvironmentDefaults(), option.WithHeader("X-Api-Key", apiKey), option.WithMaxRetries(0),
		// net/http drops Authorization on a redirect to another host, not X-Api-Key.
		option.WithHTTPClient(&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }})}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	} else {
		opts = append(opts, option.WithEnvironmentProduction())
	}
	a.client = anthropic.NewClient(opts...)
	return a
}

func (a *Anthropic) ID() string         { return a.PID }
func (a *Anthropic) Kind() Kind         { return KindAnthropic }
func (a *Anthropic) NativeSchema() bool { return true }

func (a *Anthropic) Complete(ctx context.Context, r Request) (Response, error) {
	resp, err := a.complete(ctx, r)
	var ae *APIError
	if err != nil && len(r.Schema) > 0 && errors.As(err, &ae) && (ae.Status == 400 || ae.Status == 422) &&
		(strings.Contains(ae.Message, "schema") || strings.Contains(ae.Message, "output_config")) {
		// The API does not accept this schema or the model no output format: ask
		// in the prompt once. The Manager validates the result.
		r.User += "\n\n" + SchemaInstruction(r.Schema)
		r.Schema = nil
		return a.complete(ctx, r)
	}
	return resp, err
}

func (a *Anthropic) complete(ctx context.Context, r Request) (Response, error) {
	if r.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.Timeout)
		defer cancel()
	}
	max := r.MaxTokens
	if max <= 0 {
		max = 2048
	}
	p := anthropic.MessageNewParams{
		Model:     anthropic.Model(r.Model),
		MaxTokens: int64(max),
		Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(r.User))},
	}
	if r.System != "" {
		p.System = []anthropic.TextBlockParam{{Text: r.System}}
	}
	if len(r.Schema) > 0 {
		var sch map[string]any
		if err := json.Unmarshal(r.Schema, &sch); err != nil {
			return Response{}, Permanent(fmt.Errorf("bad schema: %w", err))
		}
		p.OutputConfig = anthropic.OutputConfigParam{Format: anthropic.JSONOutputFormatParam{Schema: sch}}
	}
	var opts []option.RequestOption
	if a.HTTPClient != nil {
		opts = append(opts, option.WithHTTPClient(a.HTTPClient))
	}
	start := time.Now()
	msg, err := a.client.Messages.New(ctx, p, opts...)
	if err != nil {
		var ae *anthropic.Error
		if errors.As(err, &ae) {
			out := &APIError{Status: ae.StatusCode, Message: ae.Message}
			if ae.Response != nil {
				out.RetryAfter = parseRetryAfter(ae.Response.Header)
			}
			if out.Message == "" {
				out.Message = ae.Error()
			}
			out.Message = withoutKey(out.Message, a.APIKey)
			return Response{}, out
		}
		return Response{}, notAPI(err)
	}
	var sb strings.Builder
	for _, b := range msg.Content {
		if b.Type == "text" {
			sb.WriteString(b.AsText().Text)
		}
	}
	out := Response{
		Text:      sb.String(),
		Truncated: msg.StopReason == "max_tokens",
		Provider:  a.PID,
		Model:     contract.FirstNonBlank(string(msg.Model), r.Model),
		Duration:  time.Since(start),
		Usage: Usage{
			In: int(msg.Usage.InputTokens), Out: int(msg.Usage.OutputTokens), CachedIn: int(msg.Usage.CacheReadInputTokens),
		},
	}
	if msg.StopReason == "refusal" {
		return out, PermanentItem(i18n.NewError("llm.err.refused", contract.Clip(strings.TrimSpace(out.Text), 300)))
	}
	return out, nil
}

func (a *Anthropic) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, ErrUnsupported
}
