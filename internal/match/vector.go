package match

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Cosine is the cosine similarity of two vectors (0 for mismatched or zero vectors).
func Cosine(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// Embedder turns texts into vectors. Model names the vector space: cached
// vectors are only reused for the same model.
type Embedder interface {
	Model() string
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// SettingEmbedding holds the embedding configuration (JSON EmbeddingConfig).
const SettingEmbedding = "match.embedding"

// EmbeddingConfig selects the embedding source. Mode "auto" tries a local
// Ollama with bge-m3; "provider" uses a configured OpenAI-compatible
// provider; "off" always uses the keyword prefilter.
type EmbeddingConfig struct {
	Mode       string `json:"mode"` // auto | provider | off
	ProviderID string `json:"providerId"`
	Model      string `json:"model"`
}

// DefaultOllamaURL and DefaultOllamaModel are the "auto" target.
const (
	DefaultOllamaURL   = "http://localhost:11434"
	DefaultOllamaModel = "bge-m3"
)

type providerEmbedder struct {
	p     llm.Provider
	model string
}

func (e providerEmbedder) Model() string { return e.model }
func (e providerEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return e.p.Embed(ctx, e.model, texts)
}

// ollamaUp checks whether a local Ollama answers and has the model.
func ollamaUp(ctx context.Context, baseURL, model string) bool {
	ctx, cancel := context.WithTimeout(ctx, 700*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/tags", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return false
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return strings.Contains(string(body), `"`+model) // names look like "bge-m3:latest"
}

// ErrNoEmbedder means no embedding source is available; callers fall back to BM25.
var ErrNoEmbedder = i18n.NewError("match.noEmbeddingSource")

// ResolveEmbedder picks the embedder from the stored config. It returns
// ErrNoEmbedder when embeddings are off or unreachable.
func ResolveEmbedder(ctx context.Context, cfg EmbeddingConfig, providerFor func(ctx context.Context, id string) (llm.Provider, error)) (Embedder, error) {
	switch cfg.Mode {
	case "off":
		return nil, ErrNoEmbedder
	case "provider":
		if cfg.ProviderID == "" || cfg.Model == "" {
			return nil, ErrNoEmbedder
		}
		p, err := providerFor(ctx, cfg.ProviderID)
		if err != nil {
			return nil, err
		}
		return providerEmbedder{p: p, model: cfg.Model}, nil
	}
	// auto: local Ollama with bge-m3.
	if !ollamaUp(ctx, DefaultOllamaURL, DefaultOllamaModel) {
		return nil, ErrNoEmbedder
	}
	p, err := llm.NewOpenAICompat("ollama-embed", "ollama", DefaultOllamaURL+"/v1", "", llm.StructSchema)
	if err != nil {
		return nil, err
	}
	return providerEmbedder{p: p, model: DefaultOllamaModel}, nil
}

func textKey(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// EmbedCached returns one vector per text, computing only the ones missing
// from the SQLite cache (in batches).
func EmbedCached(ctx context.Context, st *store.Store, e Embedder, texts []string, at string) ([][]float32, error) {
	keys := make([]string, len(texts))
	for i, t := range texts {
		keys[i] = textKey(t)
	}
	have, err := st.EmbeddingGet(ctx, e.Model(), keys)
	if err != nil {
		return nil, err
	}
	var missIdx []int
	seen := map[string]bool{}
	for i, k := range keys {
		if _, ok := have[k]; !ok && !seen[k] {
			missIdx = append(missIdx, i)
			seen[k] = true
		}
	}
	const batch = 16
	for s := 0; s < len(missIdx); s += batch {
		end := min(s+batch, len(missIdx))
		in := make([]string, 0, end-s)
		for _, i := range missIdx[s:end] {
			in = append(in, texts[i])
		}
		vecs, err := e.Embed(ctx, in)
		if err != nil {
			return nil, err
		}
		if len(vecs) != len(in) {
			return nil, fmt.Errorf("embedding: %d vectors for %d texts", len(vecs), len(in))
		}
		put := map[string][]float32{}
		for n, i := range missIdx[s:end] {
			put[keys[i]] = vecs[n]
			have[keys[i]] = vecs[n]
		}
		if err := st.EmbeddingPut(ctx, e.Model(), put, at); err != nil {
			return nil, err
		}
	}
	out := make([][]float32, len(texts))
	for i, k := range keys {
		out[i] = have[k]
	}
	return out, nil
}
