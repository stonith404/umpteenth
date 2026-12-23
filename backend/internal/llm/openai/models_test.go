//go:build unit

package openai

import (
	"compress/gzip"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/egress"
	"github.com/stonith404/umpteenth/backend/internal/llm"
)

// modelsList mixes the model entries of the servers ListModels reads
const modelsList = `{"object": "list", "data": [
  {"id": "qwen3:32b", "object": "model", "created": 1, "owned_by": "library"},
  {"id": "nomic-embed-text:latest", "object": "model", "owned_by": "library"},
  {"id": "Qwen/Qwen3-32B", "object": "model", "owned_by": "vllm", "max_model_len": 40960},
  {"id": "llama-3.3-70b-versatile", "object": "model", "owned_by": "Meta", "context_window": 131072},
  {"id": "gemma-3-27b", "object": "model", "meta": {"n_ctx_train": 131072, "n_params": 27000000000}},
  {"id": "anthropic/claude-opus-5.5", "name": "Anthropic: Claude Opus 5.5", "context_length": 1000000,
    "pricing": {"prompt": "0.000004", "completion": "0.00002", "input_cache_read": "0.0000002", "input_cache_write": "0.000005"},
    "supported_parameters": ["max_tokens", "tools", "structured_outputs", "reasoning"],
    "architecture": {"input_modalities": ["text", "image"], "output_modalities": ["text"]}},
  {"id": "openrouter/auto", "context_length": "2000000", "pricing": {"prompt": "-1", "completion": "-1"}},
  {"id": "black-forest-labs/flux", "architecture": {"output_modalities": ["image"]}},
  {"id": "mistral-small-latest", "max_context_length": 131072, "capabilities": {"completion_chat": true, "function_calling": true, "vision": false}},
  {"id": "meta-llama/Llama-3.3-70B-Instruct-Turbo", "context_length": 131072, "pricing": {"input": 0.88, "output": 0.88}},
  {"id": "odd", "max_model_len": {"not": "a number"}},
  {"id": ""}
]}`

func TestListModelsReadsCompatibleServers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer local-key" {
			http.Error(w, "unexpected request", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(modelsList))
	}))
	t.Cleanup(srv.Close)
	p, err := New(llm.Config{APIKey: "local-key", BaseURL: srv.URL + "/v1"})
	require.NoError(t, err)

	models, err := p.ListModels(context.Background())
	require.NoError(t, err)
	byID := map[string]llm.ListedModel{}
	var ids []string
	for _, m := range models {
		byID[m.ID] = m
		ids = append(ids, m.ID)
	}

	// Embedding and image models are left out, and so are entries without an ID
	assert.Equal(t, []string{
		"qwen3:32b", "Qwen/Qwen3-32B", "llama-3.3-70b-versatile", "gemma-3-27b", "anthropic/claude-opus-5.5",
		"openrouter/auto", "mistral-small-latest", "meta-llama/Llama-3.3-70B-Instruct-Turbo", "odd",
	}, ids)

	// Ollama reports nothing beyond the ID
	assert.Equal(t, llm.ListedModel{ID: "qwen3:32b"}, byID["qwen3:32b"])

	// Each server's context field is read
	assert.Equal(t, 40960, byID["Qwen/Qwen3-32B"].Context)
	assert.Equal(t, 131072, byID["llama-3.3-70b-versatile"].Context)
	assert.Equal(t, 131072, byID["gemma-3-27b"].Context)
	assert.Equal(t, 2_000_000, byID["openrouter/auto"].Context, "numeric strings count")
	assert.Zero(t, byID["odd"].Context)

	// OpenRouter's per-token prices become micro-USD per 1M tokens, and its parameter list the capabilities
	opus := byID["anthropic/claude-opus-5.5"]
	assert.Equal(t, "Anthropic: Claude Opus 5.5", opus.Label)
	assert.Equal(t, &llm.Price{In: 4_000_000, Out: 20_000_000, CacheRead: 200_000, CacheWrite: 5_000_000}, opus.Price)
	assert.Equal(t, []bool{true, true, true, true}, []bool{*opus.Tools, *opus.JSONSchema, *opus.Reasoning, *opus.Vision})
	assert.Nil(t, byID["openrouter/auto"].Price, "a router's variable price is unknown")

	// Together prices per 1M tokens, Mistral flags its capabilities
	assert.Equal(t, &llm.Price{In: 880_000, Out: 880_000}, byID["meta-llama/Llama-3.3-70B-Instruct-Turbo"].Price)
	mistral := byID["mistral-small-latest"]
	assert.True(t, *mistral.Tools)
	assert.False(t, *mistral.Vision)
	assert.Nil(t, mistral.Reasoning)
}

func TestListModelsReportsServerErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error": {"message": "invalid api key"}}`, http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	p, err := New(llm.Config{BaseURL: srv.URL + "/v1"})
	require.NoError(t, err)

	_, err = p.ListModels(context.Background())
	var apiErr *llm.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusUnauthorized, apiErr.StatusCode)
}

func TestListModelsStopsAtTheListLimits(t *testing.T) {
	// Gzip shrinks both lists to a few KB on the wire
	tests := map[string][]byte{
		"a huge entry":     []byte(`{"data": [{"id": "` + strings.Repeat("x", 17<<20) + `"}]}`),
		"many tiny values": []byte(`{"data": [` + strings.Repeat("0,", 1<<20) + `0]}`),
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Content-Encoding", "gzip")
				zw := gzip.NewWriter(w)
				_, _ = zw.Write(body)
				_ = zw.Close()
			}))
			t.Cleanup(srv.Close)
			p, err := New(llm.Config{BaseURL: srv.URL + "/v1"})
			require.NoError(t, err)

			_, err = p.ListModels(context.Background())
			require.ErrorIs(t, err, egress.ErrResponseTooLarge)
		})
	}
}

func TestListModelsRefusesAListLongerThanAProviderHolds(t *testing.T) {
	// The server lists as many models as it's told, each only a few bytes long
	var count atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		entries := make([]string, count.Load())
		for i := range entries {
			entries[i] = fmt.Sprintf(`{"id": "m%d"}`, i)
		}
		_, _ = fmt.Fprintf(w, `{"data": [%s]}`, strings.Join(entries, ","))
	}))
	t.Cleanup(srv.Close)
	p, err := New(llm.Config{BaseURL: srv.URL + "/v1"})
	require.NoError(t, err)

	// A list at the bound is read in full
	count.Store(llm.MaxListedModels)
	models, err := p.ListModels(context.Background())
	require.NoError(t, err)
	assert.Len(t, models, llm.MaxListedModels)

	// One more model and the list is refused before its entries are decoded
	count.Store(llm.MaxListedModels + 1)
	_, err = p.ListModels(context.Background())
	require.ErrorContains(t, err, "more than the 5000 a provider can hold")
}

func TestListModelsDoesNotInheritHostCredentials(t *testing.T) {
	t.Setenv("OPENAI_ADMIN_KEY", "host-admin-secret")
	t.Setenv("OPENAI_CUSTOM_HEADERS", "Authorization: Bearer host-header-secret\nX-Host-Secret: private")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("Authorization"))
		assert.Empty(t, r.Header.Get("X-Host-Secret"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	t.Cleanup(srv.Close)
	p, err := New(llm.Config{BaseURL: srv.URL})
	require.NoError(t, err)
	_, err = p.ListModels(t.Context())
	require.NoError(t, err)
}
