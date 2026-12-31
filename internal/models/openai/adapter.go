// Package openai implements the OpenAI provider adapter.
// Since the gateway accepts OpenAI-format requests, this adapter
// is mostly a passthrough — it forwards the request and parses the response.
package openai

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

// normalizeMaxTokens converts max_tokens to max_completion_tokens for newer OpenAI models.
// If the client sends max_tokens (legacy), move it to max_completion_tokens and clear max_tokens.
// If both are set, max_completion_tokens takes precedence.
func normalizeMaxTokens(req *models.ChatCompletionRequest) {
	if req.MaxCompletionTokens == nil && req.MaxTokens != nil {
		req.MaxCompletionTokens = req.MaxTokens
		req.MaxTokens = nil
	}
}

// Complete sends a non-streaming chat completion request to OpenAI.
func (a *Adapter) Complete(ctx context.Context, req *models.ChatCompletionRequest) (*models.ChatCompletionResponse, error) {
	// Force stream off for non-streaming path
	reqCopy := *req
	reqCopy.Stream = false
	reqCopy.StreamOptions = nil
	normalizeMaxTokens(&reqCopy)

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
	apiKey := models.CredentialFromContext(ctx)
	if apiKey == "" {
		apiKey = a.cfg.APIKey
	}
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)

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

	// Normalize: OpenAI's prompt_tokens includes cached — extract and subtract.
	if result.Usage != nil {
		result.Usage.NormalizeForCost()
	}

	return &result, nil
}

// StreamComplete sends a streaming chat completion request to OpenAI.
// Proxies each SSE line via onChunk and returns accumulated usage.
func (a *Adapter) StreamComplete(ctx context.Context, req *models.ChatCompletionRequest, onChunk models.StreamChunkCallback) (*models.Usage, error) {
	reqCopy := *req
	reqCopy.Stream = true
	reqCopy.StreamOptions = json.RawMessage(`{"include_usage":true}`)
	normalizeMaxTokens(&reqCopy)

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
	apiKey := models.CredentialFromContext(ctx)
	if apiKey == "" {
		apiKey = a.cfg.APIKey
	}
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	if org, ok := a.cfg.Config["organization"].(string); ok && org != "" {
		httpReq.Header.Set("OpenAI-Organization", org)
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai stream request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		return nil, &models.ProviderError{
			StatusCode: resp.StatusCode,
			Body:       string(respBody),
			Provider:   "openai",
		}
	}

	var usage *models.Usage
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20) // 1MB max line

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue // SSE blank line separator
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

		// Parse chunk to extract usage from final chunk
		var chunk models.ChatCompletionChunk
		if json.Unmarshal([]byte(data), &chunk) == nil && chunk.Usage != nil {
			chunk.Usage.NormalizeForCost()
			usage = chunk.Usage
		}

		// Proxy the raw SSE line
		if err := onChunk([]byte(line + "\n\n")); err != nil {
			return usage, err
		}
	}

	if err := scanner.Err(); err != nil {
		return usage, fmt.Errorf("read stream: %w", err)
	}

	return usage, nil
}

// DiscoverModels probes the OpenAI-compatible /models endpoint.
func (a *Adapter) DiscoverModels(ctx context.Context) ([]string, error) {
	url := a.cfg.EffectiveBaseURL() + "/models"
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	apiKey := models.CredentialFromContext(ctx)
	if apiKey == "" {
		apiKey = a.cfg.APIKey
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)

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
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("decode models: %w", err)
	}

	ids := make([]string, len(result.Data))
	for i, m := range result.Data {
		ids[i] = m.ID
	}
	return ids, nil
}
