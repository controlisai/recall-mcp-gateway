package audit

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
)

// messageData represents a message in the request (used internally to avoid type issues).
type messageData struct {
	Role    string
	Content json.RawMessage
}

// requestData represents the common structure for LLM requests.
type requestData struct {
	System   json.RawMessage
	Messages []messageData
}

// AnthropicContextProvider extracts context from Anthropic Messages API requests.
type AnthropicContextProvider struct{}

func (p *AnthropicContextProvider) Framework() string {
	return "anthropic"
}

// DetectCurrentInput finds the last user message in the messages array.
func (p *AnthropicContextProvider) DetectCurrentInput(rawRequest []byte) (*MessageContext, error) {
	var req requestData
	if err := json.Unmarshal(rawRequest, &req); err != nil {
		return nil, fmt.Errorf("parse Anthropic request: %w", err)
	}

	// Find last user message
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == "user" {
			content := extractTextFromContent(req.Messages[i].Content)
			return &MessageContext{
				Role:    "user",
				Content: content,
				Index:   i,
			}, nil
		}
	}
	return nil, nil
}

// ParseContext extracts system context, conversation history, and current input.
func (p *AnthropicContextProvider) ParseContext(request, response []byte) (*ExecutionContext, error) {
	var req requestData
	if err := json.Unmarshal(request, &req); err != nil {
		return nil, fmt.Errorf("parse Anthropic context: %w", err)
	}

	ctx := &ExecutionContext{
		Framework:    "anthropic",
		GroupingType: "conversation_turn",
	}

	// Extract system context
	if len(req.System) > 0 {
		systemContent := extractTextFromContent(req.System)
		ctx.SystemContext = &MessageContext{
			Role:    "system",
			Content: systemContent,
			Index:   -1,
		}
	}

	// Extract current input (last user message)
	currentInput := p.findLastUserMessage(req.Messages)
	if currentInput != nil {
		ctx.CurrentInput = currentInput
	}

	// Extract conversation history (all messages except current input)
	for i, msg := range req.Messages {
		if msg.Role == "user" && i == p.findLastUserMessageIndex(req.Messages) {
			// Skip current input
			continue
		}
		content := extractTextFromContent(msg.Content)
		ctx.ConversationHistory = append(ctx.ConversationHistory, MessageContext{
			Role:    msg.Role,
			Content: content,
			Index:   i,
		})
	}

	// Generate context ID: hash of system context + first message of this turn
	ctx.ContextID = p.generateContextID(ctx.SystemContext, currentInput)

	return ctx, nil
}

// GroupEntries groups Anthropic entries by conversation turn (system → history → current calls).
func (p *AnthropicContextProvider) GroupEntries(entries []Entry) []AuditGroup {
	if len(entries) == 0 {
		return nil
	}

	// Group by ContextID (system + turn combination)
	groupMap := make(map[string]*AuditGroup)
	for _, entry := range entries {
		if entry.ContextID == "" {
			continue
		}
		if _, ok := groupMap[entry.ContextID]; !ok {
			groupMap[entry.ContextID] = &AuditGroup{
				ID:           entry.ContextID,
				GroupingType: "conversation_turn",
				Collapsed:    true,
			}
		}
		groupMap[entry.ContextID].Entries = append(groupMap[entry.ContextID].Entries, entry)
	}

	// Convert map to slice, sorted by most recent entry
	var groups []AuditGroup
	for _, g := range groupMap {
		groups = append(groups, *g)
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].Entries[0].Timestamp.After(groups[j].Entries[0].Timestamp)
	})

	return groups
}

// IsRetryCall detects if currEntry is a retry (same context, but messages unchanged).
func (p *AnthropicContextProvider) IsRetryCall(prevEntry, currEntry *Entry) bool {
	if prevEntry == nil || currEntry == nil {
		return false
	}
	// Same context = same conversation turn
	if prevEntry.ContextID != currEntry.ContextID {
		return false
	}
	// RetrySequence > 0 indicates retry
	return currEntry.RetrySequence > 0
}

// Helper: find last user message
func (p *AnthropicContextProvider) findLastUserMessage(messages []messageData) *MessageContext {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			content := extractTextFromContent(messages[i].Content)
			return &MessageContext{
				Role:    "user",
				Content: content,
				Index:   i,
			}
		}
	}
	return nil
}

func (p *AnthropicContextProvider) findLastUserMessageIndex(messages []messageData) int {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			return i
		}
	}
	return -1
}

func (p *AnthropicContextProvider) generateContextID(systemCtx, currentInput *MessageContext) string {
	hash := sha256.New()
	if systemCtx != nil {
		hash.Write([]byte(systemCtx.Content[:min(len(systemCtx.Content), 1024)]))
	}
	if currentInput != nil {
		hash.Write([]byte(currentInput.Content[:min(len(currentInput.Content), 256)]))
	}
	return fmt.Sprintf("ctx-%x", hash.Sum(nil))[:20]
}

// OpenAIContextProvider extracts context from OpenAI Chat Completions API requests.
type OpenAIContextProvider struct{}

func (p *OpenAIContextProvider) Framework() string {
	return "openai"
}

// DetectCurrentInput finds the last user message.
func (p *OpenAIContextProvider) DetectCurrentInput(rawRequest []byte) (*MessageContext, error) {
	var req requestData
	if err := json.Unmarshal(rawRequest, &req); err != nil {
		return nil, fmt.Errorf("parse OpenAI request: %w", err)
	}

	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == "user" {
			content := extractTextFromContent(req.Messages[i].Content)
			return &MessageContext{
				Role:    "user",
				Content: content,
				Index:   i,
			}, nil
		}
	}
	return nil, nil
}

// ParseContext extracts system context, conversation history, and current input (same as Anthropic).
func (p *OpenAIContextProvider) ParseContext(request, response []byte) (*ExecutionContext, error) {
	var req requestData
	if err := json.Unmarshal(request, &req); err != nil {
		return nil, fmt.Errorf("parse OpenAI context: %w", err)
	}

	ctx := &ExecutionContext{
		Framework:    "openai",
		GroupingType: "conversation_turn",
	}

	// OpenAI uses messages array (no separate system field in standard)
	// But some messages may have role="system"
	var systemContent string
	for _, msg := range req.Messages {
		if msg.Role == "system" {
			systemContent = extractTextFromContent(msg.Content)
			ctx.SystemContext = &MessageContext{
				Role:    "system",
				Content: systemContent,
				Index:   -1,
			}
			break
		}
	}

	// Find current input
	currentInput := p.findLastUserMessage(req.Messages)
	if currentInput != nil {
		ctx.CurrentInput = currentInput
	}

	// Extract history
	for i, msg := range req.Messages {
		if msg.Role == "user" && i == p.findLastUserMessageIndex(req.Messages) {
			continue
		}
		content := extractTextFromContent(msg.Content)
		ctx.ConversationHistory = append(ctx.ConversationHistory, MessageContext{
			Role:    msg.Role,
			Content: content,
			Index:   i,
		})
	}

	// Generate context ID: hash of system + current input
	ctx.ContextID = p.generateContextID(ctx.SystemContext, currentInput)

	return ctx, nil
}

// GroupEntries groups OpenAI entries by conversation turn (same logic as Anthropic).
func (p *OpenAIContextProvider) GroupEntries(entries []Entry) []AuditGroup {
	if len(entries) == 0 {
		return nil
	}

	groupMap := make(map[string]*AuditGroup)
	for _, entry := range entries {
		if entry.ContextID == "" {
			continue
		}
		if _, ok := groupMap[entry.ContextID]; !ok {
			groupMap[entry.ContextID] = &AuditGroup{
				ID:           entry.ContextID,
				GroupingType: "conversation_turn",
				Collapsed:    true,
			}
		}
		groupMap[entry.ContextID].Entries = append(groupMap[entry.ContextID].Entries, entry)
	}

	var groups []AuditGroup
	for _, g := range groupMap {
		groups = append(groups, *g)
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].Entries[0].Timestamp.After(groups[j].Entries[0].Timestamp)
	})

	return groups
}

// IsRetryCall detects if currEntry is a retry.
func (p *OpenAIContextProvider) IsRetryCall(prevEntry, currEntry *Entry) bool {
	if prevEntry == nil || currEntry == nil {
		return false
	}
	if prevEntry.ContextID != currEntry.ContextID {
		return false
	}
	return currEntry.RetrySequence > 0
}

// Helper: find last user message
func (p *OpenAIContextProvider) findLastUserMessage(messages []messageData) *MessageContext {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			content := extractTextFromContent(messages[i].Content)
			return &MessageContext{
				Role:    "user",
				Content: content,
				Index:   i,
			}
		}
	}
	return nil
}

func (p *OpenAIContextProvider) findLastUserMessageIndex(messages []messageData) int {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			return i
		}
	}
	return -1
}

func (p *OpenAIContextProvider) generateContextID(systemCtx, currentInput *MessageContext) string {
	hash := sha256.New()
	if systemCtx != nil {
		hash.Write([]byte(systemCtx.Content[:min(len(systemCtx.Content), 1024)]))
	}
	if currentInput != nil {
		hash.Write([]byte(currentInput.Content[:min(len(currentInput.Content), 256)]))
	}
	return fmt.Sprintf("ctx-%x", hash.Sum(nil))[:20]
}

// extractTextFromContent handles both string and []ContentPart formats.
// Canonical implementation: supports strings and arrays of content blocks (text/image/etc).
// Also used by anthropic_handler.go via this same logic.
func extractTextFromContent(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}

	// Try string first
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}

	// Try array of parts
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

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
