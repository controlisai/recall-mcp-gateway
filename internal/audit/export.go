package audit

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// ExportHandler serves GET /admin/v1/audit/export with JSON or JSONL streaming.
type ExportHandler struct {
	store            AuditStore
	adminKey         string
	sessionValidator func(r *http.Request) bool
}

// NewExportHandler creates an audit export handler.
func NewExportHandler(store AuditStore) *ExportHandler {
	return &ExportHandler{store: store}
}

// SetAuth configures admin key and session validation for auth enforcement.
func (h *ExportHandler) SetAuth(adminKey string, sessionValidator func(r *http.Request) bool) {
	h.adminKey = adminKey
	h.sessionValidator = sessionValidator
}

// ServeHTTP handles the export request.
// Query params: format (json|jsonl), from, to, agent_id, decision, tool, team_id, limit
func (h *ExportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	// Auth check
	if h.adminKey != "" {
		if r.Header.Get("X-Recall-Key") != h.adminKey {
			if h.sessionValidator == nil || !h.sessionValidator(r) {
				http.Error(w, `{"error":"authentication required"}`, http.StatusUnauthorized)
				return
			}
		}
	}

	q := r.URL.Query()
	format := q.Get("format")
	if format == "" {
		format = "jsonl"
	}
	if format != "json" && format != "jsonl" {
		http.Error(w, `{"error":"format must be 'json' or 'jsonl'"}`, http.StatusBadRequest)
		return
	}

	// Parse required date range
	fromStr := q.Get("from")
	toStr := q.Get("to")
	if fromStr == "" || toStr == "" {
		http.Error(w, `{"error":"from and to parameters are required (ISO8601)"}`, http.StatusBadRequest)
		return
	}
	from, err := time.Parse("2006-01-02", fromStr)
	if err != nil {
		from, err = time.Parse(time.RFC3339, fromStr)
		if err != nil {
			http.Error(w, `{"error":"invalid from date (use YYYY-MM-DD or RFC3339)"}`, http.StatusBadRequest)
			return
		}
	}
	to, err := time.Parse("2006-01-02", toStr)
	if err != nil {
		to, err = time.Parse(time.RFC3339, toStr)
		if err != nil {
			http.Error(w, `{"error":"invalid to date (use YYYY-MM-DD or RFC3339)"}`, http.StatusBadRequest)
			return
		}
	}
	// If parsed as date only, set to end of day
	if to.Hour() == 0 && to.Minute() == 0 && to.Second() == 0 {
		to = to.Add(24*time.Hour - time.Nanosecond)
	}

	// Build filter
	limit := 10000
	if l := q.Get("limit"); l != "" {
		fmt.Sscanf(l, "%d", &limit)
		if limit <= 0 {
			limit = 10000
		}
		if limit > 100000 {
			limit = 100000
		}
	}

	filter := SearchFilter{
		AgentID:  q.Get("agent_id"),
		Decision: q.Get("decision"),
		Tool:     q.Get("tool"),
		From:     from,
		To:       to,
		Limit:    limit,
	}

	// Team scoping from query param (handler-level; middleware scoping in Phase 2 wiring)
	if tid := q.Get("team_id"); tid != "" {
		filter.TeamIDs = []string{tid}
	}

	entries := h.store.Search(filter)

	// Generate filename
	filename := fmt.Sprintf("recall-audit-%s-to-%s.%s", fromStr, toStr, format)

	switch format {
	case "jsonl":
		h.writeJSONL(w, entries, filename)
	case "json":
		h.writeJSON(w, entries, filename)
	}
}

func (h *ExportHandler) writeJSONL(w http.ResponseWriter, entries []Entry, filename string) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)

	enc := json.NewEncoder(w)
	for _, e := range entries {
		if err := enc.Encode(e); err != nil {
			slog.Error("export write error", "error", err)
			return
		}
	}
}

func (h *ExportHandler) writeJSON(w http.ResponseWriter, entries []Entry, filename string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(entries); err != nil {
		slog.Error("export JSON write error", "error", err)
	}
}

// --- Webhook Delivery ---

// WebhookConfig defines a webhook delivery target.
type WebhookConfig struct {
	Name          string            `json:"name" yaml:"name"`
	URL           string            `json:"url" yaml:"url"`
	Format        string            `json:"format" yaml:"format"` // "json" or "jsonl"
	Headers       map[string]string `json:"headers,omitempty" yaml:"headers,omitempty"`
	BatchSize     int               `json:"batch_size" yaml:"batch_size"`
	FlushInterval time.Duration     `json:"flush_interval" yaml:"flush_interval"`
	RetryMax      int               `json:"retry_max" yaml:"retry_max"`
	RetryBackoff  time.Duration     `json:"retry_backoff" yaml:"retry_backoff"`
	Secret        string            `json:"-" yaml:"secret"` // HMAC-SHA256 signing secret
}

// WebhookSubscriber receives audit events and delivers them to a webhook in batches.
type WebhookSubscriber struct {
	config     WebhookConfig
	client     *http.Client
	buffer     []Entry
	flushTimer *time.Timer
	entryCh    chan Entry
	stopCh     chan struct{}
	doneCh     chan struct{}
}

// NewWebhookSubscriber creates a webhook subscriber.
func NewWebhookSubscriber(cfg WebhookConfig) *WebhookSubscriber {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 100
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = 30 * time.Second
	}
	if cfg.RetryMax <= 0 {
		cfg.RetryMax = 3
	}
	if cfg.RetryBackoff <= 0 {
		cfg.RetryBackoff = time.Second
	}
	if cfg.Format == "" {
		cfg.Format = "jsonl"
	}

	ws := &WebhookSubscriber{
		config:  cfg,
		client:  &http.Client{Timeout: 30 * time.Second},
		buffer:  make([]Entry, 0, cfg.BatchSize),
		entryCh: make(chan Entry, 256),
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	go ws.run()
	return ws
}

// Receive accepts an audit entry for batched delivery.
func (ws *WebhookSubscriber) Receive(e Entry) {
	select {
	case ws.entryCh <- e:
	default:
		slog.Warn("webhook subscriber buffer full, dropping entry",
			"webhook", ws.config.Name, "tool", e.Tool)
	}
}

// Stop gracefully shuts down the subscriber, flushing remaining entries.
func (ws *WebhookSubscriber) Stop() {
	close(ws.stopCh)
	<-ws.doneCh
}

func (ws *WebhookSubscriber) run() {
	defer close(ws.doneCh)
	ws.flushTimer = time.NewTimer(ws.config.FlushInterval)
	defer ws.flushTimer.Stop()

	for {
		select {
		case entry := <-ws.entryCh:
			ws.buffer = append(ws.buffer, entry)
			if len(ws.buffer) >= ws.config.BatchSize {
				ws.flush()
			}
		case <-ws.flushTimer.C:
			if len(ws.buffer) > 0 {
				ws.flush()
			}
			ws.flushTimer.Reset(ws.config.FlushInterval)
		case <-ws.stopCh:
			// Drain remaining
			for {
				select {
				case entry := <-ws.entryCh:
					ws.buffer = append(ws.buffer, entry)
				default:
					goto done
				}
			}
		done:
			if len(ws.buffer) > 0 {
				ws.flush()
			}
			return
		}
	}
}

func (ws *WebhookSubscriber) flush() {
	if len(ws.buffer) == 0 {
		return
	}

	entries := make([]Entry, len(ws.buffer))
	copy(entries, ws.buffer)
	ws.buffer = ws.buffer[:0]

	// Build payload
	var payload string
	var contentType string
	switch ws.config.Format {
	case "jsonl":
		var sb strings.Builder
		enc := json.NewEncoder(&sb)
		for _, e := range entries {
			enc.Encode(e)
		}
		payload = sb.String()
		contentType = "application/x-ndjson"
	default: // json
		data, _ := json.Marshal(entries)
		payload = string(data)
		contentType = "application/json"
	}

	// Retry loop
	for attempt := 0; attempt <= ws.config.RetryMax; attempt++ {
		if attempt > 0 {
			backoff := ws.config.RetryBackoff * time.Duration(1<<(attempt-1))
			time.Sleep(backoff)
		}

		req, err := http.NewRequest(http.MethodPost, ws.config.URL, strings.NewReader(payload))
		if err != nil {
			slog.Error("webhook request build failed", "webhook", ws.config.Name, "error", err)
			return // permanent error
		}
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("X-Recall-Webhook", ws.config.Name)
		req.Header.Set("X-Recall-Batch-Size", fmt.Sprintf("%d", len(entries)))

		for k, v := range ws.config.Headers {
			req.Header.Set(k, v)
		}

		// HMAC signature if secret configured
		if ws.config.Secret != "" {
			sig := hmacSign(ws.config.Secret, payload)
			req.Header.Set("X-Recall-Signature", "sha256="+sig)
		}

		resp, err := ws.client.Do(req)
		if err != nil {
			slog.Warn("webhook delivery failed", "webhook", ws.config.Name, "attempt", attempt+1, "error", err)
			continue
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			slog.Debug("webhook delivered", "webhook", ws.config.Name, "entries", len(entries), "status", resp.StatusCode)
			return
		}
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			slog.Error("webhook delivery rejected (permanent)", "webhook", ws.config.Name, "status", resp.StatusCode)
			return // don't retry 4xx
		}
		slog.Warn("webhook delivery failed", "webhook", ws.config.Name, "attempt", attempt+1, "status", resp.StatusCode)
	}

	slog.Error("webhook delivery exhausted retries (dead-letter)",
		"webhook", ws.config.Name, "entries", len(entries))
}
