package audit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExportHandler_JSONL(t *testing.T) {
	store := NewLogger(nil)
	now := time.Now().UTC()

	// Log some entries
	for i := 0; i < 5; i++ {
		store.Log(Entry{
			Timestamp: now.Add(-time.Duration(i) * time.Hour),
			RequestID: "req-" + string(rune('a'+i)),
			AgentID:   "agent-1",
			Tool:      "tool-" + string(rune('a'+i)),
			Decision:  "allow",
			Hash:      "hash-" + string(rune('a'+i)),
		})
	}

	handler := NewExportHandler(store)

	// Missing date range
	req := httptest.NewRequest("GET", "/admin/v1/audit/export", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing dates, got %d", w.Code)
	}

	// Valid JSONL export
	from := now.Add(-10 * time.Hour).Format("2006-01-02")
	to := now.Add(time.Hour).Format("2006-01-02")
	req = httptest.NewRequest("GET", "/admin/v1/audit/export?format=jsonl&from="+from+"&to="+to, nil)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/x-ndjson" {
		t.Errorf("expected application/x-ndjson, got %s", ct)
	}
	if cd := w.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Errorf("expected attachment disposition, got %s", cd)
	}

	// Verify each line is valid JSON
	lines := strings.Split(strings.TrimSpace(w.Body.String()), "\n")
	if len(lines) == 0 {
		t.Fatal("expected at least 1 line")
	}
	for i, line := range lines {
		var entry Entry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Errorf("line %d: invalid JSON: %v", i, err)
		}
		if entry.Hash == "" {
			t.Errorf("line %d: expected hash field in export", i)
		}
	}
}

func TestExportHandler_JSON(t *testing.T) {
	store := NewLogger(nil)
	now := time.Now().UTC()

	store.Log(Entry{
		Timestamp: now,
		RequestID: "req-1",
		AgentID:   "agent-1",
		Tool:      "tool-a",
		Decision:  "allow",
	})

	handler := NewExportHandler(store)
	from := now.Add(-time.Hour).Format("2006-01-02")
	to := now.Add(time.Hour).Format("2006-01-02")
	req := httptest.NewRequest("GET", "/admin/v1/audit/export?format=json&from="+from+"&to="+to, nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected application/json, got %s", ct)
	}

	var entries []Entry
	if err := json.Unmarshal(w.Body.Bytes(), &entries); err != nil {
		t.Fatalf("invalid JSON array: %v", err)
	}
}

func TestExportHandler_InvalidFormat(t *testing.T) {
	store := NewLogger(nil)
	handler := NewExportHandler(store)

	req := httptest.NewRequest("GET", "/admin/v1/audit/export?format=csv&from=2027-01-01&to=2027-01-31", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid format, got %d", w.Code)
	}
}

func TestHmacSign(t *testing.T) {
	sig := hmacSign("secret123", "hello world")
	if sig == "" {
		t.Fatal("expected non-empty signature")
	}
	// Same input should produce same output
	sig2 := hmacSign("secret123", "hello world")
	if sig != sig2 {
		t.Error("expected deterministic HMAC")
	}
	// Different secret should produce different output
	sig3 := hmacSign("other-secret", "hello world")
	if sig == sig3 {
		t.Error("expected different HMAC with different secret")
	}
}
