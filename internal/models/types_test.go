package models

import (
	"encoding/json"
	"testing"
)

func TestContentString_PlainString(t *testing.T) {
	msg := ChatMessage{Role: "user", Content: json.RawMessage(`"hello world"`)}
	if got := msg.ContentString(); got != "hello world" {
		t.Errorf("ContentString() = %q, want %q", got, "hello world")
	}
}

func TestContentString_ContentParts(t *testing.T) {
	msg := ChatMessage{
		Role:    "user",
		Content: json.RawMessage(`[{"type":"text","text":"hello"},{"type":"image_url","image_url":{}},{"type":"text","text":" world"}]`),
	}
	if got := msg.ContentString(); got != "hello world" {
		t.Errorf("ContentString() = %q, want %q", got, "hello world")
	}
}

func TestContentString_Empty(t *testing.T) {
	msg := ChatMessage{Role: "user"}
	if got := msg.ContentString(); got != "" {
		t.Errorf("ContentString() = %q, want empty", got)
	}
}

func TestContentString_NullContent(t *testing.T) {
	msg := ChatMessage{Role: "user", Content: json.RawMessage(`null`)}
	if got := msg.ContentString(); got != "" {
		t.Errorf("ContentString() = %q, want empty", got)
	}
}

func TestChatCompletionRequest_Marshal(t *testing.T) {
	temp := 0.7
	req := ChatCompletionRequest{
		Model:       "gpt-4o",
		Messages:    []ChatMessage{{Role: "user", Content: json.RawMessage(`"hello"`)}},
		Temperature: &temp,
	}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	json.Unmarshal(data, &parsed)
	if parsed["model"] != "gpt-4o" {
		t.Errorf("model = %v, want gpt-4o", parsed["model"])
	}
	if parsed["temperature"] != 0.7 {
		t.Errorf("temperature = %v, want 0.7", parsed["temperature"])
	}
}

func TestChatCompletionResponse_Marshal(t *testing.T) {
	resp := ChatCompletionResponse{
		ID:      "chatcmpl-123",
		Object:  "chat.completion",
		Created: 1700000000,
		Model:   "gpt-4o",
		Choices: []Choice{{
			Index:        0,
			Message:      ChatMessage{Role: "assistant", Content: json.RawMessage(`"hi"`)},
			FinishReason: "stop",
		}},
		Usage: &Usage{
			PromptTokens:     10,
			CompletionTokens: 5,
			TotalTokens:      15,
		},
	}
	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var parsed ChatCompletionResponse
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Usage.TotalTokens != 15 {
		t.Errorf("total_tokens = %d, want 15", parsed.Usage.TotalTokens)
	}
}

func TestModelUsageRecord_Fields(t *testing.T) {
	r := ModelUsageRecord{
		AgentID:      "test-agent",
		Provider:     "openai-prod",
		Model:        "gpt-4o",
		InputTokens:  100,
		OutputTokens: 50,
		Status:       "success",
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	json.Unmarshal(data, &parsed)
	if parsed["agent_id"] != "test-agent" {
		t.Errorf("agent_id = %v, want test-agent", parsed["agent_id"])
	}
}
