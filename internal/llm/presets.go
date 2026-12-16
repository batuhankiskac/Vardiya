package llm

import "strings"

// Struct modes: how a preset gets JSON out of the model.
const (
	StructSchema     = "schema"      // response_format json_schema
	StructJSONObject = "json_object" // response_format json_object + schema in prompt
	StructPrompt     = "prompt"      // instructions only
)

// Preset prefills the provider form and tunes the OpenAI-compatible adapter.
type Preset struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         Kind   `json:"kind"`
	BaseURL      string `json:"baseUrl"`
	DefaultModel string `json:"defaultModel"`
	StructMode   string `json:"structMode"`
	NeedsKey     bool   `json:"needsKey"`
	Local        bool   `json:"local"`
	Concurrency  int    `json:"concurrency"` // default per-provider concurrency
	Note         string `json:"note"`
}

// Presets lists the built-in provider presets. Base URLs and structured
// output support follow the provider documentation checked in the research
// notes (saglayicilar.md); models are suggestions the user can change.
var Presets = []Preset{
	{ID: "openai", Name: "OpenAI", Kind: KindOpenAI, BaseURL: "https://api.openai.com/v1", DefaultModel: "gpt-4o-mini", StructMode: StructSchema, NeedsKey: true, Concurrency: 4},
	{ID: "mistral", Name: "Mistral", Kind: KindOpenAI, BaseURL: "https://api.mistral.ai/v1", DefaultModel: "mistral-small-latest", StructMode: StructSchema, NeedsKey: true, Concurrency: 4, Note: "Pro/Team planında API hakkı ayrı; ücretsiz planda API yok."},
	{ID: "openrouter", Name: "OpenRouter", Kind: KindOpenAI, BaseURL: "https://openrouter.ai/api/v1", DefaultModel: "openai/gpt-4o-mini", StructMode: StructSchema, NeedsKey: true, Concurrency: 4, Note: "Şema desteği modele göre değişir; desteklenmezse otomatik düz JSON istemine düşer."},
	{ID: "nvidia", Name: "NVIDIA NIM", Kind: KindOpenAI, BaseURL: "https://integrate.api.nvidia.com/v1", DefaultModel: "meta/llama-3.3-70b-instruct", StructMode: StructPrompt, NeedsKey: true, Concurrency: 2},
	{ID: "gemini", Name: "Gemini (OpenAI uyumlu)", Kind: KindOpenAI, BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai/", DefaultModel: "gemini-flash-latest", StructMode: StructSchema, NeedsKey: true, Concurrency: 4},
	{ID: "deepseek", Name: "DeepSeek", Kind: KindOpenAI, BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", StructMode: StructJSONObject, NeedsKey: true, Concurrency: 4},
	{ID: "groq", Name: "Groq", Kind: KindOpenAI, BaseURL: "https://api.groq.com/openai/v1", DefaultModel: "llama-3.3-70b-versatile", StructMode: StructSchema, NeedsKey: true, Concurrency: 2},
	{ID: "ollama", Name: "Ollama (yerel)", Kind: KindOpenAI, BaseURL: "http://localhost:11434/v1", DefaultModel: "", StructMode: StructSchema, Local: true, Concurrency: 1, Note: "Model adını elle yaz (ör. qwen2.5:7b)."},
	{ID: "lmstudio", Name: "LM Studio (yerel)", Kind: KindOpenAI, BaseURL: "http://localhost:1234/v1", DefaultModel: "", StructMode: StructSchema, Local: true, Concurrency: 1},
	{ID: "anthropic", Name: "Anthropic API", Kind: KindAnthropic, BaseURL: "", DefaultModel: "claude-haiku-4-5", StructMode: StructSchema, NeedsKey: true, Concurrency: 4},
	{ID: "cli_claude", Name: "Claude Code (abonelik)", Kind: KindCLIClaude, DefaultModel: "haiku", StructMode: StructSchema, Concurrency: 2},
	{ID: "cli_vibe", Name: "Mistral Vibe (abonelik)", Kind: KindCLIVibe, DefaultModel: "", StructMode: StructPrompt, Concurrency: 1},
	{ID: "cli_opencode", Name: "OpenCode (isteğe bağlı)", Kind: KindCLIOpenCode, DefaultModel: "", StructMode: StructPrompt, Concurrency: 1, Note: "Kurulu değilse görünmez; çıktı biçimi doğrulanmadı."},
}

// PresetByID returns a preset ("" or unknown ids yield a zero Preset, false).
func PresetByID(id string) (Preset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// DefaultConcurrency is the per-provider limit when none is configured:
// subscription CLIs and local models are slow and quota-bound, APIs less so.
func DefaultConcurrency(kind Kind, preset string) int {
	if p, ok := PresetByID(preset); ok && p.Concurrency > 0 {
		return p.Concurrency
	}
	switch {
	case kind == KindCLIClaude:
		return 2
	case kind.IsCLI():
		return 1
	}
	return 4
}

// price is USD per million tokens (input, output). These are approximate list
// prices for rough "estimated cost" display only; unknown models report
// CostKnown=false instead of guessing. Longest matching prefix wins.
var prices = []struct {
	prefix  string
	in, out float64
}{
	{"gpt-4o-mini", 0.15, 0.60},
	{"gpt-4o", 2.50, 10.00},
	{"gpt-4.1-nano", 0.10, 0.40},
	{"gpt-4.1-mini", 0.40, 1.60},
	{"gpt-4.1", 2.00, 8.00},
	{"mistral-small", 0.20, 0.60},
	{"mistral-large", 2.00, 6.00},
	{"ministral", 0.10, 0.10},
	{"deepseek-chat", 0.27, 1.10},
	{"gemini-flash", 0.10, 0.40},
	{"gemini-2.0-flash", 0.10, 0.40},
	{"claude-haiku-4-5", 1.00, 5.00},
	{"claude-haiku", 0.80, 4.00},
	{"claude-sonnet", 3.00, 15.00},
	{"claude-opus", 15.00, 75.00},
}

// EstimateCost returns an approximate USD cost for a call, or ok=false when
// the model has no known price. Local presets cost nothing.
func EstimateCost(preset, model string, u Usage) (cost float64, ok bool) {
	if p, found := PresetByID(preset); found && p.Local {
		return 0, true
	}
	best := -1
	m := strings.ToLower(model)
	for i, p := range prices {
		if strings.Contains(m, p.prefix) && (best < 0 || len(p.prefix) > len(prices[best].prefix)) {
			best = i
		}
	}
	if best < 0 {
		return 0, false
	}
	p := prices[best]
	return (float64(u.In)*p.in + float64(u.Out)*p.out) / 1e6, true
}
