package audit

import (
	"encoding/json"
	"testing"
)

func TestAnthropicContextProvider_DetectCurrentInput(t *testing.T) {
	provider := &AnthropicContextProvider{}

	tests := []struct {
		name    string
		request []byte
		want    *MessageContext
		wantErr bool
	}{
		{
			name: "single user message",
			request: []byte(`{
				"messages": [
					{"role": "user", "content": "hello world"}
				]
			}`),
			want: &MessageContext{
				Role:    "user",
				Content: "hello world",
				Index:   0,
			},
		},
		{
			name: "multiple messages, last is user",
			request: []byte(`{
				"messages": [
					{"role": "user", "content": "first"},
					{"role": "assistant", "content": "response"},
					{"role": "user", "content": "second question"}
				]
			}`),
			want: &MessageContext{
				Role:    "user",
				Content: "second question",
				Index:   2,
			},
		},
		{
			name: "content as array",
			request: []byte(`{
				"messages": [
					{"role": "user", "content": [{"type": "text", "text": "hello"}]}
				]
			}`),
			want: &MessageContext{
				Role:    "user",
				Content: "hello",
				Index:   0,
			},
		},
		{
			name: "no user message",
			request: []byte(`{
				"messages": [
					{"role": "assistant", "content": "response"}
				]
			}`),
			want: nil,
		},
		{
			name:    "invalid json",
			request: []byte(`{invalid}`),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := provider.DetectCurrentInput(tt.request)
			if (err != nil) != tt.wantErr {
				t.Errorf("DetectCurrentInput() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if err != nil {
				return
			}
			if got == nil && tt.want == nil {
				return
			}
			if got == nil || tt.want == nil {
				t.Errorf("DetectCurrentInput() got %v, want %v", got, tt.want)
				return
			}
			if got.Role != tt.want.Role || got.Content != tt.want.Content || got.Index != tt.want.Index {
				t.Errorf("DetectCurrentInput() got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAnthropicContextProvider_ParseContext(t *testing.T) {
	provider := &AnthropicContextProvider{}

	tests := []struct {
		name        string
		request     []byte
		wantFramework string
		wantGroupingType string
		wantSystemContext bool
		wantCurrentInput bool
	}{
		{
			name: "request with system context",
			request: []byte(`{
				"system": "You are helpful.",
				"messages": [
					{"role": "user", "content": "hello"}
				]
			}`),
			wantFramework: "anthropic",
			wantGroupingType: "conversation_turn",
			wantSystemContext: true,
			wantCurrentInput: true,
		},
		{
			name: "request without system context",
			request: []byte(`{
				"messages": [
					{"role": "user", "content": "hello"}
				]
			}`),
			wantFramework: "anthropic",
			wantGroupingType: "conversation_turn",
			wantSystemContext: false,
			wantCurrentInput: true,
		},
		{
			name: "conversation history",
			request: []byte(`{
				"system": "You are helpful.",
				"messages": [
					{"role": "user", "content": "first"},
					{"role": "assistant", "content": "response"},
					{"role": "user", "content": "second"}
				]
			}`),
			wantFramework: "anthropic",
			wantGroupingType: "conversation_turn",
			wantSystemContext: true,
			wantCurrentInput: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := provider.ParseContext(tt.request, []byte("{}"))
			if err != nil {
				t.Errorf("ParseContext() error = %v", err)
				return
			}
			if got.Framework != tt.wantFramework {
				t.Errorf("ParseContext() Framework = %v, want %v", got.Framework, tt.wantFramework)
			}
			if got.GroupingType != tt.wantGroupingType {
				t.Errorf("ParseContext() GroupingType = %v, want %v", got.GroupingType, tt.wantGroupingType)
			}
			if (got.SystemContext != nil) != tt.wantSystemContext {
				t.Errorf("ParseContext() SystemContext present = %v, want %v", got.SystemContext != nil, tt.wantSystemContext)
			}
			if (got.CurrentInput != nil) != tt.wantCurrentInput {
				t.Errorf("ParseContext() CurrentInput present = %v, want %v", got.CurrentInput != nil, tt.wantCurrentInput)
			}
		})
	}
}

func TestAnthropicContextProvider_GroupEntries(t *testing.T) {
	provider := &AnthropicContextProvider{}

	entries := []Entry{
		{
			RequestID: "1",
			ContextID: "ctx-aaa",
			AgentID:   "agent-1",
			Tool:      "read_file",
			Decision:  "allow",
		},
		{
			RequestID: "2",
			ContextID: "ctx-aaa",
			AgentID:   "agent-1",
			Tool:      "execute_sql",
			Decision:  "block",
		},
		{
			RequestID: "3",
			ContextID: "ctx-bbb",
			AgentID:   "agent-2",
			Tool:      "read_file",
			Decision:  "allow",
		},
	}

	groups := provider.GroupEntries(entries)

	if len(groups) != 2 {
		t.Errorf("GroupEntries() returned %d groups, want 2", len(groups))
		return
	}

	// Check that entries are grouped by ContextID
	contextIDs := make(map[string]bool)
	for _, g := range groups {
		contextIDs[g.ID] = true
		if len(g.Entries) > 2 {
			t.Errorf("Group %s has %d entries, want at most 2", g.ID, len(g.Entries))
		}
	}

	if !contextIDs["ctx-aaa"] || !contextIDs["ctx-bbb"] {
		t.Errorf("GroupEntries() missing expected context IDs")
	}
}

func TestAnthropicContextProvider_IsRetryCall(t *testing.T) {
	provider := &AnthropicContextProvider{}

	tests := []struct {
		name     string
		prevEntry *Entry
		currEntry *Entry
		want     bool
	}{
		{
			name: "same context, no retry",
			prevEntry: &Entry{
				ContextID:     "ctx-aaa",
				RetrySequence: 0,
			},
			currEntry: &Entry{
				ContextID:     "ctx-aaa",
				RetrySequence: 0,
			},
			want: false,
		},
		{
			name: "same context, is retry",
			prevEntry: &Entry{
				ContextID:     "ctx-aaa",
				RetrySequence: 0,
			},
			currEntry: &Entry{
				ContextID:     "ctx-aaa",
				RetrySequence: 1,
			},
			want: true,
		},
		{
			name: "different context, is retry",
			prevEntry: &Entry{
				ContextID:     "ctx-aaa",
				RetrySequence: 1,
			},
			currEntry: &Entry{
				ContextID:     "ctx-bbb",
				RetrySequence: 1,
			},
			want: false,
		},
		{
			name:      "nil previous entry",
			prevEntry: nil,
			currEntry: &Entry{
				ContextID:     "ctx-aaa",
				RetrySequence: 1,
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := provider.IsRetryCall(tt.prevEntry, tt.currEntry)
			if got != tt.want {
				t.Errorf("IsRetryCall() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOpenAIContextProvider_DetectCurrentInput(t *testing.T) {
	provider := &OpenAIContextProvider{}

	tests := []struct {
		name    string
		request []byte
		want    *MessageContext
	}{
		{
			name: "single user message",
			request: []byte(`{
				"messages": [
					{"role": "user", "content": "hello"}
				]
			}`),
			want: &MessageContext{
				Role:    "user",
				Content: "hello",
				Index:   0,
			},
		},
		{
			name: "multiple messages, last is user",
			request: []byte(`{
				"messages": [
					{"role": "system", "content": "You are helpful."},
					{"role": "user", "content": "first"},
					{"role": "assistant", "content": "response"},
					{"role": "user", "content": "second"}
				]
			}`),
			want: &MessageContext{
				Role:    "user",
				Content: "second",
				Index:   3,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := provider.DetectCurrentInput(tt.request)
			if err != nil {
				t.Errorf("DetectCurrentInput() error = %v", err)
				return
			}
			if got == nil && tt.want == nil {
				return
			}
			if got == nil || tt.want == nil {
				t.Errorf("DetectCurrentInput() got %v, want %v", got, tt.want)
				return
			}
			if got.Role != tt.want.Role || got.Content != tt.want.Content {
				t.Errorf("DetectCurrentInput() got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestExtractTextFromContent(t *testing.T) {
	tests := []struct {
		name    string
		raw     json.RawMessage
		want    string
	}{
		{
			name:    "string content",
			raw:     json.RawMessage(`"hello world"`),
			want:    "hello world",
		},
		{
			name:    "array with single text",
			raw:     json.RawMessage(`[{"type": "text", "text": "hello"}]`),
			want:    "hello",
		},
		{
			name:    "array with multiple text blocks",
			raw:     json.RawMessage(`[{"type": "text", "text": "hello"}, {"type": "text", "text": "world"}]`),
			want:    "hello world",
		},
		{
			name:    "array with mixed types",
			raw:     json.RawMessage(`[{"type": "text", "text": "hello"}, {"type": "image_url", "image_url": {}}]`),
			want:    "hello",
		},
		{
			name:    "empty array",
			raw:     json.RawMessage(`[]`),
			want:    "",
		},
		{
			name:    "nil raw message",
			raw:     json.RawMessage(nil),
			want:    "",
		},
		{
			name:    "empty raw message",
			raw:     json.RawMessage(""),
			want:    "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractTextFromContent(tt.raw)
			if got != tt.want {
				t.Errorf("extractTextFromContent() = %q, want %q", got, tt.want)
			}
		})
	}
}
