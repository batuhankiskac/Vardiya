package llm

import (
	"strings"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Struct modes: how a preset gets JSON out of the model.
const (
	StructSchema     = "schema"      // response_format json_schema
	StructJSONObject = "json_object" // response_format json_object + schema in prompt
	StructPrompt     = "prompt"      // instructions only
)

// Preset groups: the order the UI lists presets in.
const (
	GroupSubscription = "subscription" // subscription CLIs (the user's own login)
	GroupAPI          = "api"          // API key (pay-as-you-go or plan key)
	GroupLocal        = "local"        // local servers
)

// PresetGroup is a display group of presets.
type PresetGroup struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// PresetGroups lists the groups in display order (labels are Turkish UI text;
// LocalizedPresetGroups / LocalizedPresets return the current UI language).
var PresetGroups = []PresetGroup{
	{ID: GroupSubscription, Label: "Abonelikler (CLI)"},
	{ID: GroupAPI, Label: "API anahtarı"},
	{ID: GroupLocal, Label: "Yerel"},
}

// Preset prefills the provider form and tunes the OpenAI-compatible adapter.
type Preset struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         Kind   `json:"kind"`
	Group        string `json:"group,omitempty"` // GroupSubscription | GroupAPI | GroupLocal
	BaseURL      string `json:"baseUrl"`
	DefaultModel string `json:"defaultModel"`
	StructMode   string `json:"structMode"`
	NeedsKey     bool   `json:"needsKey"`
	Local        bool   `json:"local"`
	// Plan: the key belongs to a flat-rate plan (quota, not per-token
	// dollars), so no cost estimate is shown.
	Plan        bool   `json:"plan,omitempty"`
	Concurrency int    `json:"concurrency"` // default per-provider concurrency
	Note        string `json:"note"`        // short Turkish info line (ToS / gray area); never blocks
}

// Presets lists the built-in provider presets, sorted by group (see
// PresetGroups). Base URLs, default models and structured-output support
// were checked against each provider's official docs in Dec 2026 (sources in
// docs/SPEC.md); models are suggestions the user can change. StructSchema is
// used only where json_schema is documented (the adapter still falls back to
// prompt instructions on 400/422); undocumented cases use StructPrompt.
var Presets = []Preset{
	// --- Subscription CLIs (shown when the binary is installed) ---
	{ID: "cli_claude", Name: "Claude Code (abonelik)", Kind: KindCLIClaude, Group: GroupSubscription, DefaultModel: "haiku", StructMode: StructSchema, Concurrency: 2},
	{ID: "cli_codex", Name: "OpenAI Codex (ChatGPT aboneliği)", Kind: KindCLICodex, Group: GroupSubscription, DefaultModel: "", StructMode: StructSchema, Concurrency: 2,
		Note: "ChatGPT Plus/Pro/Business girişini kullanır; boş model = Codex varsayılanı."},
	{ID: "cli_agy", Name: "Antigravity (Google aboneliği)", Kind: KindCLIAgy, Group: GroupSubscription, DefaultModel: "", StructMode: StructSchema, Concurrency: 2,
		Note: "Google hesabı / AI Pro girişini kullanır; sohbetler agy geçmişine kaydedilir."},
	{ID: "cli_gemini", Name: "Gemini CLI", Kind: KindCLIGemini, Group: GroupSubscription, DefaultModel: "", StructMode: StructPrompt, Concurrency: 1,
		Note: "Google, ücretsiz ve Google One kullanıcıları için Gemini CLI yerine Antigravity'yi öneriyor."},
	{ID: "cli_copilot", Name: "GitHub Copilot CLI", Kind: KindCLICopilot, Group: GroupSubscription, DefaultModel: "", StructMode: StructPrompt, Concurrency: 1,
		Note: "Copilot aboneliğinin premium istek kotasından düşer."},
	{ID: "cli_qwen", Name: "Qwen Code", Kind: KindCLIQwen, Group: GroupSubscription, DefaultModel: "", StructMode: StructPrompt, Concurrency: 1},
	{ID: "cli_grok", Name: "Grok Build (xAI aboneliği)", Kind: KindCLIGrok, Group: GroupSubscription, DefaultModel: "", StructMode: StructPrompt, Concurrency: 1,
		Note: "SuperGrok / X Premium+ girişini kullanır; beta."},
	{ID: "cli_vibe", Name: "Mistral Vibe (abonelik)", Kind: KindCLIVibe, Group: GroupSubscription, DefaultModel: "", StructMode: StructPrompt, Concurrency: 1},
	{ID: "cli_opencode", Name: "OpenCode (isteğe bağlı)", Kind: KindCLIOpenCode, Group: GroupSubscription, DefaultModel: "", StructMode: StructPrompt, Concurrency: 1, Note: "Kurulu değilse görünmez; çıktı biçimi doğrulanmadı."},

	// --- Plan keys: flat-rate subscriptions reached with an API key ---
	{ID: "opencode_go", Name: "OpenCode Go (abonelik anahtarı)", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://opencode.ai/inference/go/openai/v1", DefaultModel: "kimi-k3", StructMode: StructPrompt, NeedsKey: true, Plan: true, Concurrency: 2,
		Note: "Go, kodlama ajanları için tasarlandı ve trafik izleniyor; toplu kullanım gri alan."},
	{ID: "kimi_code", Name: "Kimi Code (üyelik anahtarı)", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.kimi.ai/coding/v1", DefaultModel: "kimi-for-coding", StructMode: StructPrompt, NeedsKey: true, Plan: true, Concurrency: 2,
		Note: "Üyelik anahtarı kodlama araçları içindir; uygulama entegrasyonu için Kimi Platform önerilir. Gri alan."},
	{ID: "zai_coding", Name: "Z.ai GLM Coding Plan", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.z.ai/api/coding/paas/v4", DefaultModel: "glm-5.4", StructMode: StructJSONObject, NeedsKey: true, Plan: true, Concurrency: 2,
		Note: "Plan yalnız Z.ai'nin desteklediği araçlar için; Vardiya listede yok. Gri alan."},

	// --- Pay-as-you-go API keys ---
	{ID: "openai", Name: "OpenAI", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.openai.com/v1", DefaultModel: "gpt-6-luna", StructMode: StructSchema, NeedsKey: true, Concurrency: 4},
	{ID: "anthropic", Name: "Anthropic API", Kind: KindAnthropic, Group: GroupAPI, BaseURL: "", DefaultModel: "claude-haiku-4-5", StructMode: StructSchema, NeedsKey: true, Concurrency: 4},
	{ID: "gemini", Name: "Gemini (OpenAI uyumlu)", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai/", DefaultModel: "gemini-flash-latest", StructMode: StructSchema, NeedsKey: true, Concurrency: 4},
	{ID: "mistral", Name: "Mistral", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.mistral.ai/v1", DefaultModel: "mistral-small-latest", StructMode: StructSchema, NeedsKey: true, Concurrency: 4, Note: "Pro/Team planında API hakkı ayrı; ücretsiz planda API yok."},
	{ID: "deepseek", Name: "DeepSeek", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", StructMode: StructJSONObject, NeedsKey: true, Concurrency: 4},
	{ID: "xai", Name: "xAI (Grok API)", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.x.ai/v1", DefaultModel: "grok-4.20-0309-non-reasoning", StructMode: StructSchema, NeedsKey: true, Concurrency: 4},
	{ID: "openrouter", Name: "OpenRouter", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://openrouter.ai/api/v1", DefaultModel: "openai/gpt-6-luna", StructMode: StructSchema, NeedsKey: true, Concurrency: 4, Note: "Şema desteği modele göre değişir; desteklenmezse otomatik düz JSON istemine düşer."},
	{ID: "vercel", Name: "Vercel AI Gateway", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://ai-gateway.vercel.sh/v1", DefaultModel: "openai/gpt-6-luna", StructMode: StructSchema, NeedsKey: true, Concurrency: 4, Note: "Model adı sağlayıcı/model biçiminde yazılır."},
	{ID: "groq", Name: "Groq", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.groq.com/openai/v1", DefaultModel: "llama-3.3-70b-versatile", StructMode: StructSchema, NeedsKey: true, Concurrency: 2},
	{ID: "cerebras", Name: "Cerebras", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.cerebras.ai/v1", DefaultModel: "qwen-3.8-27b", StructMode: StructSchema, NeedsKey: true, Concurrency: 2},
	{ID: "together", Name: "Together AI", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.together.ai/v1", DefaultModel: "MiniMaxAI/MiniMax-M3.1-Flash", StructMode: StructSchema, NeedsKey: true, Concurrency: 4},
	{ID: "fireworks", Name: "Fireworks AI", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.fireworks.ai/inference/v1", DefaultModel: "accounts/fireworks/models/kimi-k2p5", StructMode: StructSchema, NeedsKey: true, Concurrency: 4},
	{ID: "sambanova", Name: "SambaNova", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.sambanova.ai/v1", DefaultModel: "MiniMax-M3.1-Flash", StructMode: StructPrompt, NeedsKey: true, Concurrency: 2},
	{ID: "nvidia", Name: "NVIDIA NIM", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://integrate.api.nvidia.com/v1", DefaultModel: "meta/llama-3.3-70b-instruct", StructMode: StructPrompt, NeedsKey: true, Concurrency: 2},
	{ID: "huggingface", Name: "Hugging Face Inference Providers", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://router.huggingface.co/v1", DefaultModel: "deepseek-ai/DeepSeek-V4.1-Flash:cheapest", StructMode: StructPrompt, NeedsKey: true, Concurrency: 2, Note: "İnce ayarlı (fine-grained) ve Inference Providers izni olan token gerekir."},
	{ID: "nebius", Name: "Nebius Token Factory", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.tokenfactory.nebius.com/v1/", DefaultModel: "", StructMode: StructPrompt, NeedsKey: true, Concurrency: 2, Note: "Model adını Nebius kataloğundan seçip yaz."},
	{ID: "novita", Name: "Novita AI", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.novita.ai/openai", DefaultModel: "deepseek/deepseek-v4.1-flash", StructMode: StructPrompt, NeedsKey: true, Concurrency: 2},
	{ID: "opencode_zen", Name: "OpenCode Zen (kullandıkça öde)", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://opencode.ai/inference/openai/v1", DefaultModel: "deepseek-v4.1-flash", StructMode: StructPrompt, NeedsKey: true, Concurrency: 4},
	{ID: "moonshot", Name: "Moonshot (Kimi API)", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.moonshot.ai/v1", DefaultModel: "kimi-k3.1-pro", StructMode: StructJSONObject, NeedsKey: true, Concurrency: 2},
	{ID: "zai", Name: "Z.ai (GLM API)", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.z.ai/api/paas/v4", DefaultModel: "glm-5.3-flash", StructMode: StructJSONObject, NeedsKey: true, Concurrency: 2},
	{ID: "dashscope", Name: "Alibaba Model Studio (Qwen)", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://dashscope-intl.aliyuncs.com/compatible-mode/v1", DefaultModel: "qwen-plus", StructMode: StructPrompt, NeedsKey: true, Concurrency: 2, Note: "Singapur bölgesi anahtarı gerekir."},
	{ID: "minimax", Name: "MiniMax", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.minimax.io/v1", DefaultModel: "MiniMax-M3.1-Flash", StructMode: StructPrompt, NeedsKey: true, Concurrency: 2},
	{ID: "cohere", Name: "Cohere (uyumluluk API'si)", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://api.cohere.ai/compatibility/v1", DefaultModel: "command-a-plus-05-2026", StructMode: StructJSONObject, NeedsKey: true, Concurrency: 2},
	{ID: "azure_openai", Name: "Azure OpenAI", Kind: KindOpenAI, Group: GroupAPI, BaseURL: "https://KAYNAK-ADI.openai.azure.com/openai/v1/", DefaultModel: "", StructMode: StructSchema, NeedsKey: true, Concurrency: 4,
		Note: "Adresteki KAYNAK-ADI kısmını kendi kaynağınla değiştir; model alanına dağıtım adını yaz."},

	// --- Local servers (no key) ---
	{ID: "ollama", Name: "Ollama (yerel)", Kind: KindOpenAI, Group: GroupLocal, BaseURL: "http://localhost:11434/v1", DefaultModel: "", StructMode: StructSchema, Local: true, Concurrency: 1, Note: "Model adını elle yaz (ör. qwen2.5:7b)."},
	{ID: "lmstudio", Name: "LM Studio (yerel)", Kind: KindOpenAI, Group: GroupLocal, BaseURL: "http://localhost:1234/v1", DefaultModel: "", StructMode: StructSchema, Local: true, Concurrency: 1},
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
	{"gpt-6-luna", 0.10, 0.50},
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
	{"claude-haiku-5-5", 0.10, 0.50},
	{"claude-haiku-4-5", 1.00, 5.00},
	{"claude-haiku", 0.80, 4.00},
	{"claude-sonnet-5", 2.00, 10.00},
	{"claude-sonnet", 3.00, 15.00},
	{"claude-opus-5-6", 4.00, 20.00},
	{"claude-opus-5-5", 4.00, 20.00},
	{"claude-opus-5", 5.00, 25.00},
	{"claude-opus-4-8", 5.00, 25.00},
	{"claude-opus-4-7", 5.00, 25.00},
	{"claude-opus-4-6", 5.00, 25.00},
	{"claude-opus-4-5", 5.00, 25.00},
	{"claude-opus", 15.00, 75.00},
}

// EstimateCost returns an approximate USD cost for a call, or ok=false when
// the model has no known price. Local presets cost nothing.
func EstimateCost(preset, model string, u Usage) (cost float64, ok bool) {
	if p, found := PresetByID(preset); found && p.Local {
		return 0, true
	} else if found && p.Plan {
		return 0, false // flat-rate plan: quota, not dollars
	}
	best := -1
	m := strings.ToLower(model)
	if strings.HasSuffix(m, ":free") { // OpenRouter
		return 0, true
	}
	if strings.Contains(m, "claude") {
		m = strings.ReplaceAll(m, ".", "-") // gateways write claude-opus-4.8
	}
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

// LocalizedPresetGroups returns PresetGroups with labels in the UI language.
func LocalizedPresetGroups() []PresetGroup {
	out := make([]PresetGroup, len(PresetGroups))
	for i, g := range PresetGroups {
		out[i] = g
		if k := i18n.KeyPresetGroup(g.ID); i18n.Has(k) {
			out[i].Label = i18n.L(k)
		}
	}
	return out
}

// LocalizedPresets returns a copy of Presets whose Name and Note follow the UI
// language. Presets without a "preset.<id>.name/note" message keep their text
// (brand names stay as they are). The Turkish literals in Presets are the
// fallback and must match the Turkish messages.
func LocalizedPresets() []Preset {
	out := make([]Preset, len(Presets))
	copy(out, Presets)
	for i := range out {
		if k := i18n.KeyPresetName(out[i].ID); i18n.Has(k) {
			out[i].Name = i18n.L(k)
		}
		if k := i18n.KeyPresetNote(out[i].ID); i18n.Has(k) {
			out[i].Note = i18n.L(k)
		}
	}
	return out
}

// ProviderName is the name of a provider for the UI. One that still has the
// name of its preset, which was stored in the language of that day, follows the
// UI language.
func ProviderName(p model.ProviderConfig) string {
	if k := i18n.KeyPresetName(p.Preset); i18n.Has(k) && (p.Name == i18n.T(i18n.TR, k) || p.Name == i18n.T(i18n.EN, k)) {
		return i18n.L(k)
	}
	return p.Name
}
