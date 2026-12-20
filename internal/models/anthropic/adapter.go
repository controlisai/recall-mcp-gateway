// Package anthropic implements the Anthropic provider adapter.
// Translates OpenAI-format requests to the Anthropic Messages API
// and converts responses back to OpenAI format.
package anthropic

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/models"
)

const anthropicAPIVersion = "2023-06-01"

// Adapter handles communication with the Anthropic Messages API.
type Adapter struct {
	cfg    models.ProviderConfig
	client *http.Client
}

// New creates an Anthropic adapter.
func New(cfg models.ProviderConfig, client *http.Client) models.Adapter {
	return &Adapter{cfg: cfg, client: client}
}

// ProviderName returns the provider instance name.
func (a *Adapter) ProviderName() string { return a.cfg.Name }

// messagesRequest is the Anthropic Messages API request format.
type messagesRequest struct {
	Model       string            `json:"model"`
	Messages    []anthropicMsg    `json:"messages"`
	System      string            `json:"system,omitempty"`
	MaxTokens   int               `json:"max_tokens"`
	Temperature *float64          `json:"temperature,omitempty"`
	TopP        *float64          `json:"top_p,omitempty"`
	Stop        json.RawMessage   `json:"stop_sequences,omitempty"`
	Stream      bool              `json:"stream,omitempty"`
}

type anthropicMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// messagesResponse is the Anthropic Messages API response format.
type messagesResponse struct {
	ID      string `json:"id"`
	Type    string `json:"type"` // "message"
	Role    string `json:"role"` // "assistant"
	Model   string `json:"model"`
	Content []struct {
		Type string `json:"type"` // "text"
		Text string `json:"text"`
	} `json:"content"`
	StopReason string `json:"stop_reason"`
	Usage      struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
		CacheRead    int `json:"cache_read_input_tokens,omitempty"`
	} `json:"usage"`
}

// Complete sends a non-streaming chat completion request to Anthropic.
func (a *Adapter) Complete(ctx context.Context, req *models.ChatCompletionRequest) (*models.ChatCompletionResponse, error) {
	anthropicReq := a.translateRequest(req)

	body, err := json.Marshal(anthropicReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := a.cfg.EffectiveBaseURL() + "/v1/messages"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	apiKey := models.CredentialFromContext(ctx)
	if apiKey == "" {
		apiKey = a.cfg.APIKey
	}
	httpReq.Header.Set("x-api-key", apiKey)
	httpReq.Header.Set("anthropic-version", anthropicAPIVersion)

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("anthropic request: %w", err)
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
			Provider:   "anthropic",
		}
	}

	var anthropicResp messagesResponse
	if err := json.Unmarshal(respBody, &anthropicResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return a.translateResponse(&anthropicResp), nil
}

// StreamComplete sends a streaming request to Anthropic and translates SSE events to OpenAI format.
func (a *Adapter) StreamComplete(ctx context.Context, req *models.ChatCompletionRequest, onChunk models.StreamChunkCallback) (*models.Usage, error) {
	anthropicReq := a.translateRequest(req)
	anthropicReq.Stream = true

	body, err := json.Marshal(anthropicReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := a.cfg.EffectiveBaseURL() + "/v1/messages"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	apiKey := models.CredentialFromContext(ctx)
	if apiKey == "" {
		apiKey = a.cfg.APIKey
	}
	httpReq.Header.Set("x-api-key", apiKey)
	httpReq.Header.Set("anthropic-version", anthropicAPIVersion)

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("anthropic stream request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		return nil, &models.ProviderError{
			StatusCode: resp.StatusCode,
			Body:       string(respBody),
			Provider:   "anthropic",
		}
	}

	// Translate Anthropic SSE events to OpenAI chunk format
	var usage *models.Usage
	var msgID string
	var model string
	created := time.Now().Unix()

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "event: ") {
			continue
		}
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")

		var event map[string]any
		if json.Unmarshal([]byte(data), &event) != nil {
			continue
		}

		eventType, _ := event["type"].(string)

		switch eventType {
		case "message_start":
			if msg, ok := event["message"].(map[string]any); ok {
				msgID, _ = msg["id"].(string)
				model, _ = msg["model"].(string)
				// Extract input tokens from message_start usage
				if u, ok := msg["usage"].(map[string]any); ok {
					inputTokens, _ := u["input_tokens"].(float64)
					usage = &models.Usage{PromptTokens: int(inputTokens)}
				}
			}

		case "content_block_delta":
			if delta, ok := event["delta"].(map[string]any); ok {
				text, _ := delta["text"].(string)
				if text == "" {
					continue
				}
				// Emit OpenAI-format chunk
				chunk := models.ChatCompletionChunk{
					ID:      msgID,
					Object:  "chat.completion.chunk",
					Created: created,
					Model:   model,
					Choices: []models.ChunkChoice{{
						Index: 0,
						Delta: models.ChatMessage{
							Content: mustMarshal(text),
						},
					}},
				}
				chunkJSON, _ := json.Marshal(chunk)
				if err := onChunk([]byte("data: " + string(chunkJSON) + "\n\n")); err != nil {
					return usage, err
				}
			}

		case "message_delta":
			if delta, ok := event["delta"].(map[string]any); ok {
				stopReason, _ := delta["stop_reason"].(string)
				finishReason := "stop"
				if stopReason == "max_tokens" {
					finishReason = "length"
				}
				// Final chunk with finish_reason
				chunk := models.ChatCompletionChunk{
					ID:      msgID,
					Object:  "chat.completion.chunk",
					Created: created,
					Model:   model,
					Choices: []models.ChunkChoice{{
						Index:        0,
						Delta:        models.ChatMessage{},
						FinishReason: &finishReason,
					}},
				}
				// Extract output tokens
				if u, ok := event["usage"].(map[string]any); ok {
					outputTokens, _ := u["output_tokens"].(float64)
					if usage == nil {
						usage = &models.Usage{}
					}
					usage.CompletionTokens = int(outputTokens)
					usage.TotalTokens = usage.PromptTokens + int(outputTokens)
					chunk.Usage = usage
				}
				chunkJSON, _ := json.Marshal(chunk)
				if err := onChunk([]byte("data: " + string(chunkJSON) + "\n\n")); err != nil {
					return usage, err
				}
			}

		case "message_stop":
			if err := onChunk([]byte("data: [DONE]\n\n")); err != nil {
				return usage, err
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return usage, fmt.Errorf("read stream: %w", err)
	}

	return usage, nil
}

func mustMarshal(s string) json.RawMessage {
	b, _ := json.Marshal(s)
	return b
}

// translateRequest converts an OpenAI-format request to Anthropic Messages format.
func (a *Adapter) translateRequest(req *models.ChatCompletionRequest) *messagesRequest {
	ar := &messagesRequest{
		Model:       req.Model,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Stop:        req.Stop,
		MaxTokens:   8192, // default
	}

	if req.MaxTokens != nil {
		ar.MaxTokens = *req.MaxTokens
	}

	for _, m := range req.Messages {
		content := m.ContentString()
		if m.Role == "system" {
			ar.System = content
			continue
		}
		role := m.Role
		if role == "tool" {
			role = "user" // Anthropic doesn't have a "tool" role in simple text mode
		}
		ar.Messages = append(ar.Messages, anthropicMsg{
			Role:    role,
			Content: content,
		})
	}

	return ar
}

// translateResponse converts an Anthropic Messages response to OpenAI format.
func (a *Adapter) translateResponse(resp *messagesResponse) *models.ChatCompletionResponse {
	var contentText string
	for _, c := range resp.Content {
		if c.Type == "text" {
			contentText += c.Text
		}
	}

	contentJSON, _ := json.Marshal(contentText)

	finishReason := "stop"
	switch resp.StopReason {
	case "max_tokens":
		finishReason = "length"
	case "end_turn", "stop_sequence":
		finishReason = "stop"
	}

	cachedTokens := resp.Usage.CacheRead

	return &models.ChatCompletionResponse{
		ID:      resp.ID,
		Object:  "chat.completion",
		Created: 0, // Anthropic doesn't return a creation timestamp
		Model:   resp.Model,
		Choices: []models.Choice{
			{
				Index: 0,
				Message: models.ChatMessage{
					Role:    "assistant",
					Content: contentJSON,
				},
				FinishReason: finishReason,
			},
		},
		Usage: &models.Usage{
			PromptTokens:     resp.Usage.InputTokens,
			CompletionTokens: resp.Usage.OutputTokens,
			TotalTokens:      resp.Usage.InputTokens + resp.Usage.OutputTokens,
			CachedTokens:     cachedTokens,
		},
	}
}
