package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/admin"
	"github.com/controlisai/recall-mcp-gateway/internal/audit"
)

// TestConsolidation_EndToEndFlow verifies complete data flow from request to response.
// Simulates: request → store search → filtering → pagination → JSON response.
func TestConsolidation_EndToEndFlow(t *testing.T) {
	// Setup: Create store with mixed framework entries
	store, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	// Add entries with different frameworks
	now := time.Now()

	// 5 Anthropic tool calls by claude-code agent (mix of turns)
	for i := 0; i < 5; i++ {
		contextID := "ctx-turn1"
		if i >= 3 {
			contextID = "ctx-turn2" // Last 2 from turn2
		}
		store.Log(audit.Entry{
			Timestamp:     now.Add(time.Duration(i) * time.Second),
			RequestID:     fmt.Sprintf("req-anth-%d", i+1),
			AgentID:       "claude-code",
			Tool:          fmt.Sprintf("tool_%d", i+1),
			FrameworkType: "claude-code",
			CallType:      "tool",
			ContextID:     contextID,
			GroupingType:  "conversation_turn",
			Decision:      "allow",
		})
	}

	// 2 OpenAI model calls by agent-2
	for i := 0; i < 2; i++ {
		store.Log(audit.Entry{
			Timestamp:     now.Add(time.Duration(i+5) * time.Second),
			RequestID:     fmt.Sprintf("req-oai-%d", i+1),
			AgentID:       "agent-2",
			Tool:          "chat",
			FrameworkType: "unknown",
			CallType:      "model",
			ContextID:     fmt.Sprintf("ctx-turn%d", i+2),
			GroupingType:  "conversation_turn",
			Decision:      "allow",
			Model:         "gpt-4",
		})
	}

	// Create handler with auth
	handler := admin.NewConsolidationHandler(store, nil)
	handler.SetAuth("admin-secret", nil)

	// Debug: Verify entries were actually stored
	allStored := store.Search(audit.SearchFilter{Limit: 100})
	if len(allStored) != 7 {
		t.Logf("DEBUG: store contains %d entries, expected 7", len(allStored))
		for i, e := range allStored {
			t.Logf("  Entry %d: framework=%s calltype=%s", i, e.FrameworkType, e.CallType)
		}
		t.Fatalf("store only contains %d entries", len(allStored))
	}
	t.Logf("DEBUG: Store has correct %d entries", len(allStored))

	// Test 1: Fetch all entries
	t.Run("fetch_all_entries", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/admin/v1/audit/entries?limit=50", nil)
		req.Header.Set("X-Recall-Key", "admin-secret")
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}

		var result audit.ConsolidatedResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}

		if len(result.Entries) != 7 {
			t.Logf("DEBUG: Response body: %s", w.Body.String())
			t.Logf("DEBUG: Parsed result has %d entries", len(result.Entries))
			t.Errorf("expected 7 entries, got %d", len(result.Entries))
		}

		// Verify framework metadata is populated
		for _, e := range result.Entries {
			if e.FrameworkType == "" {
				t.Error("FrameworkType not populated")
			}
			if e.ContextID == "" {
				t.Error("ContextID not populated")
			}
		}
	})

	// Test 2: Filter by framework (claude-code)
	t.Run("filter_by_framework_claude_code", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/admin/v1/audit/entries?framework=claude-code", nil)
		req.Header.Set("X-Recall-Key", "admin-secret")
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)

		var result audit.ConsolidatedResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}

		if len(result.Entries) != 5 {
			t.Errorf("expected 5 claude-code entries, got %d", len(result.Entries))
		}

		for _, e := range result.Entries {
			if e.FrameworkType != "claude-code" {
				t.Errorf("got framework %s, want claude-code", e.FrameworkType)
			}
		}
	})

	// Test 3: Filter by callType (model only)
	t.Run("filter_by_calltype_model", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/admin/v1/audit/entries?callType=model", nil)
		req.Header.Set("X-Recall-Key", "admin-secret")
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)

		var result audit.ConsolidatedResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}

		if len(result.Entries) != 2 {
			t.Errorf("expected 2 model calls, got %d", len(result.Entries))
		}

		for _, e := range result.Entries {
			if e.CallType != "model" {
				t.Errorf("got callType %s, want model", e.CallType)
			}
		}
	})

	// Test 4: Filter by agent
	t.Run("filter_by_agent", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/admin/v1/audit/entries?agent=claude-code", nil)
		req.Header.Set("X-Recall-Key", "admin-secret")
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)

		var result audit.ConsolidatedResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}

		if len(result.Entries) != 5 {
			t.Errorf("expected 5 claude-code entries, got %d", len(result.Entries))
		}

		for _, e := range result.Entries {
			if e.AgentID != "claude-code" {
				t.Errorf("got agent %s, want claude-code", e.AgentID)
			}
		}
	})

	// Test 5: Combined filters (framework + callType)
	t.Run("combined_filters", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/admin/v1/audit/entries?framework=claude-code&callType=tool", nil)
		req.Header.Set("X-Recall-Key", "admin-secret")
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)

		var result audit.ConsolidatedResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}

		if len(result.Entries) != 5 {
			t.Errorf("expected 5 claude-code tool calls, got %d", len(result.Entries))
		}

		for _, e := range result.Entries {
			if e.FrameworkType != "claude-code" || e.CallType != "tool" {
				t.Errorf("unexpected filtering: %s/%s", e.FrameworkType, e.CallType)
			}
		}
	})

	// Test 6: Pagination
	t.Run("pagination_first_page", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/admin/v1/audit/entries?limit=3", nil)
		req.Header.Set("X-Recall-Key", "admin-secret")
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)

		var result audit.ConsolidatedResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}

		if len(result.Entries) != 3 {
			t.Errorf("expected 3 entries on first page, got %d", len(result.Entries))
		}

		if result.NextCursor == nil {
			t.Error("expected pagination cursor for second page")
		}

		if result.NextCursor != nil && result.NextCursor.TotalOffset != 3 {
			t.Errorf("cursor offset = %d, want 3", result.NextCursor.TotalOffset)
		}
	})

	// Test 7: Response schema validation
	t.Run("response_schema_complete", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/admin/v1/audit/entries?limit=1", nil)
		req.Header.Set("X-Recall-Key", "admin-secret")
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)

		var result audit.ConsolidatedResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}

		e := result.Entries[0]

		// Verify Phase 1 framework fields
		requiredFields := []struct {
			name string
			ok   bool
		}{
			{"Timestamp", !e.Timestamp.IsZero()},
			{"RequestID", e.RequestID != ""},
			{"AgentID", e.AgentID != ""},
			{"Tool", e.Tool != ""},
			{"Decision", e.Decision != ""},
			{"FrameworkType", e.FrameworkType != ""},
			{"ContextID", e.ContextID != ""},
			{"CallType", e.CallType != ""},
		}

		for _, field := range requiredFields {
			if !field.ok {
				t.Errorf("missing or invalid field: %s", field.name)
			}
		}

		// Verify LLM fields for model calls
		if e.CallType == "model" {
			if e.Model == "" {
				t.Error("model call missing Model field")
			}
			if e.Provider == "" {
				t.Error("model call missing Provider field")
			}
		}
	})

	// Test 8: Different context IDs indicate different turns
	t.Run("context_id_groups_turns", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/admin/v1/audit/entries?framework=claude-code&limit=100", nil)
		req.Header.Set("X-Recall-Key", "admin-secret")
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)

		var result audit.ConsolidatedResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}

		// Should have entries from at least 2 turns (turn1 and turn2)
		contextIDs := make(map[string]bool)
		for _, e := range result.Entries {
			contextIDs[e.ContextID] = true
		}

		if len(contextIDs) < 2 {
			t.Errorf("expected at least 2 different context IDs, got %d", len(contextIDs))
		}
	})
}

// TestConsolidation_AuthenticationRequired verifies auth is properly enforced.
func TestConsolidation_AuthenticationRequired(t *testing.T) {
	store, _ := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	defer store.Close()

	store.Log(audit.Entry{Tool: "test", Decision: "allow"})

	handler := admin.NewConsolidationHandler(store, nil)
	handler.SetAuth("secret-key", nil)

	req := httptest.NewRequest("GET", "/admin/v1/audit/entries", nil)
	w := httptest.NewRecorder()

	// Request without auth should be rejected
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated request got status %d, want 401", w.Code)
	}

	// Request with correct auth should succeed
	req = httptest.NewRequest("GET", "/admin/v1/audit/entries", nil)
	req.Header.Set("X-Recall-Key", "secret-key")
	w = httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("authenticated request got status %d, want 200", w.Code)
	}
}

// TestConsolidation_NoAuthWhenNotConfigured verifies endpoint is accessible when no adminKey is set.
func TestConsolidation_NoAuthWhenNotConfigured(t *testing.T) {
	store, _ := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	defer store.Close()

	store.Log(audit.Entry{Tool: "test", Decision: "allow"})

	handler := admin.NewConsolidationHandler(store, nil)
	// No auth configured (empty adminKey)

	req := httptest.NewRequest("GET", "/admin/v1/audit/entries", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("unauthenticated request to no-auth endpoint got status %d, want 200", w.Code)
	}
}
