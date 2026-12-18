// Package ollama implements the Ollama provider adapter.
// Ollama exposes an OpenAI-compatible endpoint at /v1/chat/completions,
// so this adapter is a lightweight passthrough with Ollama-specific defaults.
package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/controlisai/recall-mcp-gateway/internal/models"
)

// Adapter handles communication with an Ollama instance.
type Adapter struct {
	cfg    models.ProviderConfig
	client *http.Client
}

// New creates an Ollama adapter.
func New(cfg models.ProviderConfig, client *http.Client) models.Adapter {
	return &Adapter{cfg: cfg, client: client}
}

// ProviderName returns the provider instance name.
func (a *Adapter) ProviderName() string { return a.cfg.Name }

// Complete sends a non-streaming chat completion request to Ollama.
// Ollama supports the OpenAI-compatible /v1/chat/completions endpoint.
func (a *Adapter) Complete(ctx context.Context, req *models.ChatCompletionRequest) (*models.ChatCompletionResponse, error) {
	reqCopy := *req
	reqCopy.Stream = false
	reqCopy.StreamOptions = nil

	body, err := json.Marshal(reqCopy)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := a.cfg.EffectiveBaseURL() + "/v1/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	// Ollama doesn't require auth by default, but support it if configured
	if a.cfg.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ollama request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20)) // 10MB response limit
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, &models.ProviderError{
			StatusCode: resp.StatusCode,
			Body:       string(respBody),
			Provider:   "ollama",
		}
	}

	var result models.ChatCompletionResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &result, nil
}
