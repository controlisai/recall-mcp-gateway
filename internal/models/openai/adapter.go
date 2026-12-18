// Package openai implements the OpenAI provider adapter.
// Since the gateway accepts OpenAI-format requests, this adapter
// is mostly a passthrough — it forwards the request and parses the response.
package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/controlisai/recall-mcp-gateway/internal/models"
)

// Adapter handles communication with the OpenAI API.
type Adapter struct {
	cfg    models.ProviderConfig
	client *http.Client
}

// New creates an OpenAI adapter.
func New(cfg models.ProviderConfig, client *http.Client) models.Adapter {
	return &Adapter{cfg: cfg, client: client}
}

// ProviderName returns the provider instance name.
func (a *Adapter) ProviderName() string { return a.cfg.Name }

// Complete sends a non-streaming chat completion request to OpenAI.
func (a *Adapter) Complete(ctx context.Context, req *models.ChatCompletionRequest) (*models.ChatCompletionResponse, error) {
	// Force stream off for non-streaming path
	reqCopy := *req
	reqCopy.Stream = false
	reqCopy.StreamOptions = nil

	body, err := json.Marshal(reqCopy)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := a.cfg.EffectiveBaseURL() + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)

	// Optional org header
	if org, ok := a.cfg.Config["organization"].(string); ok && org != "" {
		httpReq.Header.Set("OpenAI-Organization", org)
	}
	if proj, ok := a.cfg.Config["project"].(string); ok && proj != "" {
		httpReq.Header.Set("OpenAI-Project", proj)
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai request: %w", err)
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
			Provider:   "openai",
		}
	}

	var result models.ChatCompletionResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &result, nil
}
