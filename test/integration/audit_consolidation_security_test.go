package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/controlisai/recall-mcp-gateway/internal/admin"
	"github.com/controlisai/recall-mcp-gateway/internal/audit"
)

// TestConsolidationAuth_AdminKeyRequired verifies authentication is enforced.
func TestConsolidationAuth_AdminKeyRequired(t *testing.T) {
	store, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	// Add test entry
	store.Log(audit.Entry{
		Tool:     "test",
		Decision: "allow",
	})

	handler := admin.NewConsolidationHandler(store, nil)
	handler.SetAuth("secret-admin-key", nil)

	tests := []struct {
		name           string
		authHeader     string
		expectStatus   int
		expectError    bool
	}{
		{
			name:         "no auth header",
			authHeader:   "",
			expectStatus: http.StatusUnauthorized,
			expectError:  true,
		},
		{
			name:         "wrong admin key",
			authHeader:   "X-Recall-Key: wrong-key",
			expectStatus: http.StatusForbidden,
			expectError:  true,
		},
		{
			name:         "correct admin key",
			authHeader:   "X-Recall-Key: secret-admin-key",
			expectStatus: http.StatusOK,
			expectError:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/admin/v1/audit/entries", nil)
			if tt.authHeader != "" {
				// Extract key from "X-Recall-Key: <value>" format
				parts := strings.SplitN(tt.authHeader, ": ", 2)
				if len(parts) == 2 {
					req.Header.Set(parts[0], parts[1])
				}
			}
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, req)

			if w.Code != tt.expectStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.expectStatus)
			}

			if tt.expectError && w.Code < 400 {
				t.Errorf("expected error status, got %d", w.Code)
			}
		})
	}
}

// TestConsolidationValidation_InvalidFramework verifies query param validation.
func TestConsolidationValidation_InvalidFramework(t *testing.T) {
	store, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	handler := admin.NewConsolidationHandler(store, nil)
	// No auth required for this test

	tests := []struct {
		name         string
		query        string
		expectStatus int
	}{
		{
			name:         "valid framework",
			query:        "?framework=claude-code",
			expectStatus: http.StatusOK,
		},
		{
			name:         "invalid framework",
			query:        "?framework=invalid-framework",
			expectStatus: http.StatusBadRequest,
		},
		{
			name:         "valid callType",
			query:        "?callType=tool",
			expectStatus: http.StatusOK,
		},
		{
			name:         "invalid callType",
			query:        "?callType=invalid",
			expectStatus: http.StatusBadRequest,
		},
		{
			name:         "invalid agentID with path traversal",
			query:        "?agent=../../etc/passwd",
			expectStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/admin/v1/audit/entries"+tt.query, nil)
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, req)

			if w.Code != tt.expectStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.expectStatus)
			}
		})
	}
}

// TestConsolidationPagination_MultiSource verifies pagination tracks both sources.
func TestConsolidationPagination_MultiSource(t *testing.T) {
	store, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	// Add entries from both frameworks
	for i := 0; i < 60; i++ {
		framework := "anthropic"
		if i%2 == 0 {
			framework = "openai"
		}
		store.Log(audit.Entry{
			Tool:          "chat",
			Decision:      "allow",
			FrameworkType: framework,
			CallType:      "model",
		})
	}

	handler := admin.NewConsolidationHandler(store, nil)

	req := httptest.NewRequest("GET", "/admin/v1/audit/entries?limit=10", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	var result audit.ConsolidatedResult
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if len(result.Entries) == 0 {
		t.Error("expected entries in result")
	}

	if result.NextCursor == nil {
		t.Error("expected pagination cursor for second page")
	}

	if result.NextCursor != nil {
		if result.NextCursor.Sources == nil || len(result.NextCursor.Sources) == 0 {
			t.Error("expected sources in pagination cursor for multi-source tracking")
		}
	}
}

// TestConsolidationFiltering_AllParams verifies all filter parameters work together.
func TestConsolidationFiltering_AllParams(t *testing.T) {
	store, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	// Add mixed entries
	store.Log(audit.Entry{
		Tool:          "query_db",
		Decision:      "allow",
		FrameworkType: "claude-code",
		CallType:      "tool",
		AgentID:       "agent-1",
		Signals:       []audit.SignalEntry{{Name: "pii_detected"}},
	})
	store.Log(audit.Entry{
		Tool:          "chat",
		Decision:      "allow",
		FrameworkType: "unknown",
		CallType:      "model",
		AgentID:       "agent-2",
	})

	handler := admin.NewConsolidationHandler(store, nil)

	tests := []struct {
		name        string
		query       string
		expectCount int
	}{
		{
			name:        "filter by framework",
			query:       "?framework=claude-code",
			expectCount: 1,
		},
		{
			name:        "filter by callType",
			query:       "?callType=model",
			expectCount: 1,
		},
		{
			name:        "filter by agent",
			query:       "?agent=agent-1",
			expectCount: 1,
		},
		{
			name:        "filter by signal",
			query:       "?signal=pii_detected",
			expectCount: 1,
		},
		{
			name:        "combine filters",
			query:       "?framework=claude-code&callType=tool&agent=agent-1",
			expectCount: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/admin/v1/audit/entries"+tt.query, nil)
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", w.Code)
			}

			var result audit.ConsolidatedResult
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatalf("failed to parse response: %v", err)
			}

			if len(result.Entries) != tt.expectCount {
				t.Errorf("got %d entries, want %d", len(result.Entries), tt.expectCount)
			}
		})
	}
}

// TestConsolidationResponse_ValidJSON verifies response format is correct.
func TestConsolidationResponse_ValidJSON(t *testing.T) {
	store, err := audit.NewSQLiteStore(audit.SQLiteConfig{Path: ":memory:"})
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	store.Log(audit.Entry{
		Tool:          "test",
		Decision:      "allow",
		FrameworkType: "claude-code",
	})

	handler := admin.NewConsolidationHandler(store, nil)

	req := httptest.NewRequest("GET", "/admin/v1/audit/entries", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	// Verify response is valid JSON
	var result audit.ConsolidatedResult
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("response is not valid JSON: %v", err)
	}

	// Verify required fields are present
	if len(result.Entries) == 0 {
		t.Error("expected entries in response")
	}

	if result.Total == 0 {
		t.Error("expected Total field in response")
	}

	// Verify framework metadata is included
	if result.Entries[0].FrameworkType == "" {
		t.Error("expected FrameworkType in entry")
	}
}
