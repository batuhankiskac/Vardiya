// Package llm is the provider-independent LLM layer: one Provider interface,
// adapters (OpenAI-compatible, Anthropic, CLI wrappers), and a Manager that
// adds routing, retries, concurrency limits, structured-output repair, a
// response cache and usage logging. Persistence sits behind the small ports
// of deps.go (Deps); the production adapter is *store.Store, but this package
// never imports internal/store, so store schema changes cannot break it.
//
// Invariants:
//   - API keys come from the OS keychain (KeyStore) and are never logged,
//     stored in SQLite or sent to the frontend.
//   - CLI adapters only spawn the user's installed binary; they never read
//     its credentials and strip provider API-key variables (ANTHROPIC_API_KEY
//     for `claude`, OPENAI_API_KEY for `codex`, ...) that would silently
//     switch the CLI from the user's subscription to API billing.
//   - Adapters return raw model text; Manager owns JSON extraction, schema
//     validation and the single repair retry.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

// Kind identifies an adapter family.
type Kind string

const (
	KindOpenAI      Kind = "openai" // any OpenAI-compatible endpoint
	KindAnthropic   Kind = "anthropic"
	KindCLIClaude   Kind = "cli_claude"
	KindCLIVibe     Kind = "cli_vibe"
	KindCLIOpenCode Kind = "cli_opencode"
	KindCLICodex    Kind = "cli_codex"   // OpenAI Codex CLI (ChatGPT plan)
	KindCLIGemini   Kind = "cli_gemini"  // Google Gemini CLI
	KindCLIAgy      Kind = "cli_agy"     // Google Antigravity CLI
	KindCLICopilot  Kind = "cli_copilot" // GitHub Copilot CLI
	KindCLIQwen     Kind = "cli_qwen"    // Qwen Code
	KindCLIGrok     Kind = "cli_grok"    // xAI Grok Build CLI
)

// IsCLI reports whether the kind spawns a local process (subscription based).
// Every CLI kind has an entry in cliKinds (cli.go).
func (k Kind) IsCLI() bool {
	_, ok := cliKinds[k]
	return ok
}

// Task classes used by routing (see Manager.Route).
const (
	ClassBulk    = "bulk"    // extraction, matching prefilter: cheap and many
	ClassQuality = "quality" // CV / cover letters: few and important
)

// Classes lists every known task class. Iteration sites range over it so a
// future class cannot be missed; ValidClass validates against it.
var Classes = []string{ClassBulk, ClassQuality}

// Request is one completion. Schema (a JSON Schema document) asks for a JSON
// object; leave it nil for free text.
type Request struct {
	Model       string
	System      string
	User        string
	Schema      json.RawMessage
	SchemaName  string // identifier for providers that name schemas
	MaxTokens   int
	Temperature *float64
	Timeout     time.Duration
}

// Usage counts tokens of one call.
type Usage struct {
	In       int
	Out      int
	CachedIn int
}

// Response is one completion result.
type Response struct {
	Text      string          // raw text from the model
	JSON      json.RawMessage // set when a Schema was requested: validated JSON
	Usage     Usage
	CostUSD   float64
	CostKnown bool // false when the price is unknown or the call is subscription based
	Provider  string
	Model     string
	Duration  time.Duration
	Cached    bool
	Truncated bool `json:",omitempty"` // the answer was cut at the token limit
}

// Provider is one configured LLM backend.
type Provider interface {
	ID() string
	Kind() Kind
	// NativeSchema reports whether Complete enforces Request.Schema itself.
	// When false the Manager adds JSON instructions to the prompt.
	NativeSchema() bool
	Complete(ctx context.Context, r Request) (Response, error)
	// Embed is optional; adapters without embeddings return ErrUnsupported.
	Embed(ctx context.Context, model string, in []string) ([][]float32, error)
}

// ErrUnsupported is returned by Embed on adapters without embeddings.
var ErrUnsupported = errors.New("llm: operation not supported by this provider")

// APIError is an HTTP-level failure; Manager decides retries from it.
type APIError struct {
	Status     int
	Message    string
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return "HTTP " + itoa(e.Status)
	}
	return "HTTP " + itoa(e.Status) + ": " + e.Message
}

// Retryable reports whether the same request may succeed later.
func (e *APIError) Retryable() bool {
	switch e.Status {
	case 408, 409, 425, 429:
		return true
	}
	return e.Status >= 500
}

// retryable is implemented by errors that know whether a retry makes sense.
type retryable interface{ Retryable() bool }

// isRetryable classifies any error: context errors never, APIError by status,
// other errors (network) yes, errors marked permanent no.
func isRetryable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	var p *permanentError
	if errors.As(err, &p) {
		return false
	}
	var r retryable
	if errors.As(err, &r) {
		return r.Retryable()
	}
	return true
}

type permanentError struct{ err error }

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

// IsPermanent reports whether err is marked as not worth retrying (bad key,
// no provider configured, invalid output after repair ...).
func IsPermanent(err error) bool {
	var p *permanentError
	return errors.As(err, &p)
}

// Permanent wraps err so Manager does not retry it.
func Permanent(err error) error { return &permanentError{err: err} }

type itemError struct{ err error }

func (e *itemError) Error() string { return e.err.Error() }
func (e *itemError) Unwrap() error { return e.err }

// PermanentItem is Permanent for a problem of this one request (an empty
// posting, an answer that stays invalid after repair). Batch runs skip the
// item and go on; a plain Permanent error (no provider, bad key) would fail
// every other item too.
func PermanentItem(err error) error { return Permanent(&itemError{err: err}) }

// IsItemError reports whether err was created by PermanentItem.
func IsItemError(err error) bool {
	var i *itemError
	return errors.As(err, &i)
}

// Fault tells whose problem a failed call is.
type Fault int

const (
	FaultItem     Fault = iota // this one request; others may work
	FaultDown                  // the provider: outage, rate limit, network
	FaultRejected              // the provider refuses every call: key, balance, model, no provider
)

var reAccount = regexp.MustCompile(`(?i)credit balance|billing|api[ _-]?key|insufficient (balance|credit|quota|funds)|quota`)

// reNoModel is a model name the provider does not know or no longer offers.
var reNoModel = regexp.MustCompile(`(?i)\b(invalid|unknown|unsupported) model( name| id)?["'\s]*([:,.]|$)|\bnot a valid model\b|\bmodel (is required|parameter\b)|` +
	`\bmodel:? (\S{1,120} )?((does )?not exist|(was |is |could )?not (be )?found|(has been |was |is )?(decommissioned|deprecated|retired)|is no longer (supported|available)|is not supported by any)`)

// reFlagged: the moderation of OpenRouter refuses one text with 403.
var reFlagged = regexp.MustCompile(`(?i)\b(input was flagged|requires moderation)\b`)

// FaultOf classifies an error returned by Manager.Run.
func FaultOf(err error) Fault {
	if err == nil || IsItemError(err) {
		return FaultItem
	}
	if IsPermanent(err) {
		return FaultRejected
	}
	var api *APIError
	if errors.As(err, &api) {
		switch api.Status {
		case 400, 413, 422:
			// An empty balance (Anthropic), a bad key (Gemini) or an unknown model
			// (Mistral, Groq, DeepSeek, OpenRouter) comes as 400 too.
			if api.Status == 400 && (reAccount.MatchString(api.Message) || reNoModel.MatchString(api.Message)) {
				return FaultRejected
			}
			return FaultItem
		case 403:
			if reFlagged.MatchString(api.Message) {
				return FaultItem
			}
			return FaultRejected
		case 401, 402, 404: // 404: a retired model or a wrong address
			return FaultRejected
		}
	}
	return FaultDown
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
