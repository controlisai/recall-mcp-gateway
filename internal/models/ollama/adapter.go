// Package ollama implements the Ollama provider adapter.
// Ollama exposes an OpenAI-compatible endpoint at /v1/chat/completions,
// so this adapter is a lightweight passthrough with Ollama-specific defaults.
package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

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
	apiKey := models.CredentialFromContext(ctx)
	if apiKey == "" {
		apiKey = a.cfg.APIKey
	}
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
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

// StreamComplete sends a streaming chat completion request to Ollama.
// Ollama supports OpenAI-compatible SSE streaming.
func (a *Adapter) StreamComplete(ctx context.Context, req *models.ChatCompletionRequest, onChunk models.StreamChunkCallback) (*models.Usage, error) {
	reqCopy := *req
	reqCopy.Stream = true
	reqCopy.StreamOptions = json.RawMessage(`{"include_usage":true}`)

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
	apiKey := models.CredentialFromContext(ctx)
	if apiKey == "" {
		apiKey = a.cfg.APIKey
	}
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ollama stream request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		return nil, &models.ProviderError{
			StatusCode: resp.StatusCode,
			Body:       string(respBody),
			Provider:   "ollama",
		}
	}

	var usage *models.Usage
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			if err := onChunk([]byte(line + "\n\n")); err != nil {
				return usage, err
			}
			break
		}

		var chunk models.ChatCompletionChunk
		if json.Unmarshal([]byte(data), &chunk) == nil && chunk.Usage != nil {
			usage = chunk.Usage
		}

		if err := onChunk([]byte(line + "\n\n")); err != nil {
			return usage, err
		}
	}

	if err := scanner.Err(); err != nil {
		return usage, fmt.Errorf("read stream: %w", err)
	}

	return usage, nil
}

// DiscoverModels probes Ollama's /api/tags endpoint for installed models.
func (a *Adapter) DiscoverModels(ctx context.Context) ([]string, error) {
	baseURL := a.cfg.EffectiveBaseURL()
	url := baseURL + "/api/tags"
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	apiKey := models.CredentialFromContext(ctx)
	if apiKey == "" {
		apiKey = a.cfg.APIKey
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list models: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list models: HTTP %d", resp.StatusCode)
	}

	var result struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("decode models: %w", err)
	}

	ids := make([]string, len(result.Models))
	for i, m := range result.Models {
		ids[i] = m.Name
	}
	return ids, nil
}
