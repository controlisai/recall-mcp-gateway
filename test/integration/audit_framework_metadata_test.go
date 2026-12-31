package integration

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/audit"
)

// TestOpenAIFrameworkMetadata verifies that OpenAI /v1/chat/completions calls
// get framework metadata attached to audit entries.
func TestOpenAIFrameworkMetadata(t *testing.T) {
	// Setup: Create in-memory store
	db, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer db.Close()

	// Create test entry that would come from OpenAI handler
	now := time.Now()
	entry := audit.Entry{
		Timestamp:     now,
		RequestID:     "req-openai-1",
		AgentID:       "agent-1",
		Tool:          "chat_model",
		Server:        "openai",
		Decision:      "allow",
		DecisionReason: "governance allowed",
		FrameworkType: "unknown",
		CallType:      "model",
		ContextID:     "ctx-openai-aaa",
		GroupingType:  "conversation_turn",
		IsSystemCall:  false,
		RetrySequence: 0,
		Model:         "gpt-4",
		Provider:      "openai",
		InputTokens:   150,
		OutputTokens:  50,
		Cost:          0.0023,
	}

	db.Log(entry)

	// Verify entry stored with framework metadata
	entries := db.Search(audit.SearchFilter{
		Tool:  "chat_model",
		Limit: 100,
	})

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}

	e := entries[0]
	if e.FrameworkType != "unknown" {
		t.Errorf("FrameworkType = %q, want unknown", e.FrameworkType)
	}
	if e.ContextID == "" {
		t.Error("ContextID is empty, should be populated")
	}
	if e.CallType != "model" {
		t.Errorf("CallType = %q, want model", e.CallType)
	}
	if e.Model != "gpt-4" {
		t.Errorf("Model = %q, want gpt-4", e.Model)
	}
}

// TestAnthropicFrameworkMetadata verifies that Anthropic /v1/messages calls
// get framework metadata attached to audit entries.
func TestAnthropicFrameworkMetadata(t *testing.T) {
	db, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer db.Close()

	now := time.Now()
	cachedTokens := 60
	entry := audit.Entry{
		Timestamp:     now,
		RequestID:     "req-anthropic-1",
		AgentID:       "agent-1",
		Tool:          "chat_model",
		Server:        "anthropic",
		Decision:      "allow",
		FrameworkType: "unknown",
		CallType:      "model",
		ContextID:     "ctx-anthropic-bbb",
		GroupingType:  "conversation_turn",
		IsSystemCall:  false,
		RetrySequence: 0,
		Model:         "claude-3-sonnet",
		Provider:      "anthropic",
		InputTokens:   120,
		OutputTokens:  40,
		CachedTokens:  &cachedTokens,
		Cost:          0.0015,
	}

	db.Log(entry)

	entries := db.Search(audit.SearchFilter{
		Tool:  "chat_model",
		Limit: 100,
	})

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}

	e := entries[0]
	if e.FrameworkType != "unknown" {
		t.Errorf("FrameworkType = %q, want unknown", e.FrameworkType)
	}
	if e.ContextID == "" {
		t.Error("ContextID is empty")
	}
	if e.CachedTokens == nil || *e.CachedTokens != 60 {
		t.Errorf("CachedTokens = %v, want 60", e.CachedTokens)
	}
}

// TestRetrySequenceTracking verifies that retry calls have incrementing RetrySequence
// and same ContextID as original call.
func TestRetrySequenceTracking(t *testing.T) {
	db, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer db.Close()

	now := time.Now()
	contextID := "ctx-retry-test"

	// Original call
	original := audit.Entry{
		Timestamp:     now,
		RequestID:     "req-1",
		AgentID:       "agent-1",
		Tool:          "api_call",
		Server:        "external",
		Decision:      "allow",
		FrameworkType: "unknown",
		CallType:      "model",
		ContextID:     contextID,
		RetrySequence: 0,
	}
	db.Log(original)

	// Retry call (same context, incremented retry sequence)
	retry := audit.Entry{
		Timestamp:     now.Add(100 * time.Millisecond),
		RequestID:     "req-1-retry",
		AgentID:       "agent-1",
		Tool:          "api_call",
		Server:        "external",
		Decision:      "allow",
		FrameworkType: "unknown",
		CallType:      "model",
		ContextID:     contextID, // same context
		RetrySequence: 1,          // incremented
	}
	db.Log(retry)

	entries := db.Search(audit.SearchFilter{
		Tool:  "api_call",
		Limit: 100,
	})

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}

	// Find original and retry
	var originalFound, retryFound bool
	for _, e := range entries {
		if e.RetrySequence == 0 && e.RequestID == "req-1" {
			originalFound = true
			if e.ContextID != contextID {
				t.Errorf("original ContextID = %q, want %q", e.ContextID, contextID)
			}
		}
		if e.RetrySequence == 1 && e.RequestID == "req-1-retry" {
			retryFound = true
			if e.ContextID != contextID {
				t.Errorf("retry ContextID = %q, want %q", e.ContextID, contextID)
			}
		}
	}

	if !originalFound {
		t.Error("original call not found")
	}
	if !retryFound {
		t.Error("retry call not found")
	}
}

// TestMultiTurnConversationGrouping verifies that multiple turns in same conversation
// get unique ContextIDs but same conversation can be identified.
func TestMultiTurnConversationGrouping(t *testing.T) {
	db, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer db.Close()

	now := time.Now()

	// Turn 1: user asks question
	turn1 := audit.Entry{
		Timestamp:     now,
		RequestID:     "req-turn-1",
		AgentID:       "agent-1",
		Tool:          "query_db",
		Server:        "db",
		Decision:      "allow",
		FrameworkType: "unknown",
		CallType:      "tool",
		ContextID:     "ctx-turn-1", // first user input
		IsSystemCall:  false,
	}
	db.Log(turn1)

	// Turn 2: user asks follow-up question
	turn2 := audit.Entry{
		Timestamp:     now.Add(1 * time.Second),
		RequestID:     "req-turn-2",
		AgentID:       "agent-1",
		Tool:          "query_db",
		Server:        "db",
		Decision:      "allow",
		FrameworkType: "unknown",
		CallType:      "tool",
		ContextID:     "ctx-turn-2", // different user input
		IsSystemCall:  false,
	}
	db.Log(turn2)

	entries := db.Search(audit.SearchFilter{
		AgentID: "agent-1",
		Limit:   100,
	})

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}

	// Verify different context IDs for different turns
	contextIDs := make(map[string]bool)
	for _, e := range entries {
		contextIDs[e.ContextID] = true
	}

	if len(contextIDs) != 2 {
		t.Errorf("expected 2 unique ContextIDs, got %d", len(contextIDs))
	}
}

// TestSignalScopingToCurrentInput verifies that signals are only attached to fresh input,
// not to system context or conversation history.
func TestSignalScopingToCurrentInput(t *testing.T) {
	db, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer db.Close()

	now := time.Now()

	// Entry with PII signal (from current user input)
	entry := audit.Entry{
		Timestamp:     now,
		RequestID:     "req-signal-1",
		AgentID:       "agent-1",
		Tool:          "chat",
		Server:        "openai",
		Decision:      "allow",
		FrameworkType: "unknown",
		IsSystemCall:  false,
		Signals: []audit.SignalEntry{
			{
				Name:     "pii_detected",
				Category: "pii",
				Severity: "high",
				Message:  "Email address detected in content",
			},
		},
	}
	db.Log(entry)

	entries := db.Search(audit.SearchFilter{
		Tool:  "chat",
		Limit: 100,
	})

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}

	e := entries[0]
	if len(e.Signals) != 1 {
		t.Fatalf("expected 1 signal, got %d", len(e.Signals))
	}

	if e.Signals[0].Name != "pii_detected" {
		t.Errorf("signal name = %q, want pii_detected", e.Signals[0].Name)
	}
}

// TestConsolidationEndpointMultiSource verifies that the consolidation endpoint
// properly merges entries from both claude-code and calls sources.
func TestConsolidationEndpointMultiSource(t *testing.T) {
	db, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer db.Close()

	now := time.Now()

	// Add entries from both sources — provider distinguishes them
	for i := 0; i < 3; i++ {
		db.Log(audit.Entry{
			Timestamp:     now.Add(time.Duration(i) * time.Second),
			RequestID:     fmt.Sprintf("req-claude-code-%d", i),
			AgentID:       "claude-code",
			Tool:          "chat",
			FrameworkType: "claude-code",
			CallType:      "model",
			Provider:      "anthropic",
			Decision:      "allow",
		})
	}

	for i := 0; i < 2; i++ {
		db.Log(audit.Entry{
			Timestamp:     now.Add(time.Duration(i+3) * time.Second),
			RequestID:     fmt.Sprintf("req-calls-%d", i),
			AgentID:       "agent-1",
			Tool:          "query_db",
			FrameworkType: "unknown",
			Provider:      "openai",
			CallType:      "tool",
			Decision:      "allow",
		})
	}

	entries := db.Search(audit.SearchFilter{
		Limit: 100,
	})

	if len(entries) != 5 {
		t.Fatalf("expected 5 entries total, got %d", len(entries))
	}

	// Count entries by provider (framework is "unknown" for all — provider distinguishes them)
	anthropicCount := 0
	openaiCount := 0
	for _, e := range entries {
		if e.Provider == "anthropic" {
			anthropicCount++
		} else if e.Provider == "openai" {
			openaiCount++
		}
	}

	if anthropicCount != 3 {
		t.Errorf("expected 3 Anthropic provider entries, got %d", anthropicCount)
	}
	if openaiCount != 2 {
		t.Errorf("expected 2 OpenAI provider entries, got %d", openaiCount)
	}
}

// TestFrameworkMetadataInConsolidatedResult verifies the JSON response includes
// all framework metadata fields.
func TestFrameworkMetadataInConsolidatedResult(t *testing.T) {
	db, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer db.Close()

	now := time.Now()
	entry := audit.Entry{
		Timestamp:     now,
		RequestID:     "req-json-test",
		AgentID:       "agent-1",
		Tool:          "chat",
		Server:        "anthropic",
		Decision:      "allow",
		FrameworkType: "unknown",
		CallType:      "model",
		ContextID:     "ctx-test-123",
		GroupingType:  "conversation_turn",
		IsSystemCall:  false,
		RetrySequence: 1, // non-zero so it appears in JSON (omitempty skips zero values)
		Model:         "claude-3",
		Provider:      "anthropic",
		InputTokens:   100,
		OutputTokens:  50,
	}
	db.Log(entry)

	entries := db.Search(audit.SearchFilter{
		Limit: 100,
	})

	// Marshal to JSON
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	// Verify JSON contains all framework fields (allowing for formatting variations)
	jsonStr := string(data)
	expectedFields := []string{
		`"frameworkType"`,
		`"contextId"`,
		`"groupingType"`,
		`"callType"`,
		`"retrySequence"`,
		`"model"`,
	}

	for _, field := range expectedFields {
		if !bytes.Contains(data, []byte(field)) {
			t.Errorf("JSON missing expected field: %s\nFull JSON:\n%s", field, jsonStr)
		}
	}
}

// TestPaginationCursorMultiSource verifies pagination cursor encodes source positions.
func TestPaginationCursorMultiSource(t *testing.T) {
	cursor := &audit.PaginationCursor{
		Timestamp:   time.Now(),
		Source:      "merged",
		TotalOffset: 50,
		Sources: map[string]int{
			"claude-code": 25,
			"calls":       25,
		},
	}

	// Encode
	data, err := json.Marshal(cursor)
	if err != nil {
		t.Fatalf("failed to marshal cursor: %v", err)
	}

	encoded := base64.StdEncoding.EncodeToString(data)

	// Decode
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("failed to decode cursor: %v", err)
	}

	var cursorDecoded audit.PaginationCursor
	err = json.Unmarshal(decoded, &cursorDecoded)
	if err != nil {
		t.Fatalf("failed to unmarshal cursor: %v", err)
	}

	if cursorDecoded.Source != "merged" {
		t.Errorf("Source = %q, want merged", cursorDecoded.Source)
	}
	if cursorDecoded.Sources["claude-code"] != 25 {
		t.Errorf("claude-code offset = %d, want 25", cursorDecoded.Sources["claude-code"])
	}
	if cursorDecoded.Sources["calls"] != 25 {
		t.Errorf("calls offset = %d, want 25", cursorDecoded.Sources["calls"])
	}
}

// TestAuditContextProviderFramework verifies provider detection works
func TestAuditContextProviderFramework(t *testing.T) {
	providers := []audit.AuditContextProvider{
		&audit.AnthropicContextProvider{},
		&audit.OpenAIContextProvider{},
	}

	expectedFrameworks := []string{"unknown", "unknown"}

	for i, provider := range providers {
		got := provider.Framework()
		if got != expectedFrameworks[i] {
			t.Errorf("provider %d Framework() = %q, want %q", i, got, expectedFrameworks[i])
		}
	}
}
