// Package framework provides framework-agnostic context extraction for LLM audit entries.
// This is a leaf package with zero internal dependencies — safe to import from any package.
package framework

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

// Context holds framework-specific metadata extracted from an LLM request.
type Context struct {
	ContextID    string // grouping key: hash of system + current input
	GroupingType string // "conversation_turn", "dag_node", "agent_step"
	IsSystemCall bool   // true when no user messages (internal/system call)
}

// messageData represents a message in an LLM request.
type messageData struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

// requestData represents the common structure for LLM requests (Anthropic + OpenAI).
type requestData struct {
	System   json.RawMessage `json:"system"`
	Messages []messageData   `json:"messages"`
}

// ParseAnthropicContext extracts context from an Anthropic Messages API request body.
// Mirrors audit.AnthropicContextProvider.ParseContext() algorithm.
func ParseAnthropicContext(body []byte) Context {
	var req requestData
	if err := json.Unmarshal(body, &req); err != nil {
		return Context{GroupingType: "conversation_turn"}
	}

	// Extract system context text
	systemText := extractTextFromContent(req.System)

	// Find last user message
	lastUserText := findLastUserText(req.Messages)

	// Generate contextID: hash of system (truncated) + user input (truncated)
	hash := sha256.New()
	if systemText != "" {
		t := systemText
		if len(t) > 1024 {
			t = t[:1024]
		}
		hash.Write([]byte(t))
	}
	if lastUserText != "" {
		t := lastUserText
		if len(t) > 256 {
			t = t[:256]
		}
		hash.Write([]byte(t))
	}
	contextID := fmt.Sprintf("ctx-%x", hash.Sum(nil))[:20]

	return Context{
		ContextID:    contextID,
		GroupingType: "conversation_turn",
		IsSystemCall: lastUserText == "",
	}
}

// ParseOpenAIContext extracts context from an OpenAI Chat Completions request body.
// Mirrors audit.OpenAIContextProvider.ParseContext() algorithm.
func ParseOpenAIContext(body []byte) Context {
	var req requestData
	if err := json.Unmarshal(body, &req); err != nil {
		return Context{GroupingType: "conversation_turn"}
	}

	// OpenAI: system context is a message with role="system"
	var systemText string
	for _, msg := range req.Messages {
		if msg.Role == "system" {
			systemText = extractTextFromContent(msg.Content)
			break
		}
	}

	// Find last user message
	lastUserText := findLastUserText(req.Messages)

	// Generate contextID: hash of system + current input
	hash := sha256.New()
	if systemText != "" {
		t := systemText
		if len(t) > 1024 {
			t = t[:1024]
		}
		hash.Write([]byte(t))
	}
	if lastUserText != "" {
		t := lastUserText
		if len(t) > 256 {
			t = t[:256]
		}
		hash.Write([]byte(t))
	}
	contextID := fmt.Sprintf("ctx-%x", hash.Sum(nil))[:20]

	return Context{
		ContextID:    contextID,
		GroupingType: "conversation_turn",
		IsSystemCall: lastUserText == "",
	}
}

func findLastUserText(messages []messageData) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			return extractTextFromContent(messages[i].Content)
		}
	}
	return ""
}

// extractTextFromContent handles both string and []ContentPart formats.
func extractTextFromContent(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}

	// Try string first
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}

	// Try array of content blocks
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var result string
		for _, p := range parts {
			if p.Type == "text" && p.Text != "" {
				if result != "" {
					result += " "
				}
				result += p.Text
			}
		}
		return result
	}

	return ""
}
