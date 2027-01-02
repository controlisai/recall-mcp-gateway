package models

import (
	"math"
	"math/rand"
	"net/http"
	"strings"
	"time"
)

// FailureClass categorizes provider errors for retry/fallback decisions.
type FailureClass int

const (
	// FailureTransient is a temporary server error (5xx, network, DNS).
	// Action: retry same key with exponential backoff.
	FailureTransient FailureClass = iota

	// FailureRateLimited is a 429 rate limit hit.
	// Action: rotate to next credential, then backoff.
	FailureRateLimited

	// FailurePermanentKey is a credential-specific failure (401, 403, quota, model not found).
	// Action: mark key dead for this request, try next key or fallback provider.
	FailurePermanentKey

	// FailurePermanentRequest is a request-level error (400, 413, 422).
	// Action: fail immediately, no retry, no fallback.
	FailurePermanentRequest

	// FailureContentFiltered is a content policy violation.
	// Action: fail immediately, not a provider issue.
	FailureContentFiltered
)

// String returns a human-readable name for the failure class.
func (f FailureClass) String() string {
	switch f {
	case FailureTransient:
		return "transient"
	case FailureRateLimited:
		return "rate_limited"
	case FailurePermanentKey:
		return "permanent_key"
	case FailurePermanentRequest:
		return "permanent_request"
	case FailureContentFiltered:
		return "content_filtered"
	default:
		return "unknown"
	}
}

// permanentKeyPatterns are error body substrings indicating credential-specific failures.
var permanentKeyPatterns = []string{
	"insufficient_quota",
	"invalid_api_key",
	"model_not_found",
	"model_decommissioned",
	"unsupported_country",
	"account_deactivated",
	"billing_not_active",
}

// ClassifyError determines the failure class from an error and optional HTTP status/body.
func ClassifyError(err error, statusCode int, body string) FailureClass {
	if err == nil {
		return FailureTransient // shouldn't happen, but safe default
	}

	// Check for ProviderError with status code
	if pe, ok := err.(*ProviderError); ok {
		return classifyStatusCode(pe.StatusCode, pe.Body)
	}

	// Network/DNS/timeout errors are transient
	errMsg := err.Error()
	if isNetworkError(errMsg) {
		return FailureTransient
	}

	// Fall back to status code if provided
	if statusCode > 0 {
		return classifyStatusCode(statusCode, body)
	}

	return FailureTransient
}

// classifyStatusCode maps HTTP status codes to failure classes.
func classifyStatusCode(status int, body string) FailureClass {
	switch {
	case status == http.StatusTooManyRequests:
		return FailureRateLimited

	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return FailurePermanentKey

	case status == http.StatusPaymentRequired:
		// 402 = quota exhausted
		return FailurePermanentKey

	case status == http.StatusBadRequest || status == http.StatusRequestEntityTooLarge ||
		status == http.StatusUnprocessableEntity:
		// Check if it's a content filter vs genuine bad request
		bodyLower := strings.ToLower(body)
		if strings.Contains(bodyLower, "content_filter") || strings.Contains(bodyLower, "content_policy") {
			return FailureContentFiltered
		}
		return FailurePermanentRequest

	case status == http.StatusNotFound:
		// 404 from provider usually means model not found (key-specific)
		return FailurePermanentKey

	case status >= 500:
		return FailureTransient

	default:
		// Check body for permanent key patterns
		bodyLower := strings.ToLower(body)
		for _, pattern := range permanentKeyPatterns {
			if strings.Contains(bodyLower, pattern) {
				return FailurePermanentKey
			}
		}
		return FailureTransient
	}
}

// isNetworkError checks if the error message indicates a network-level failure.
func isNetworkError(msg string) bool {
	networkPatterns := []string{
		"connection refused",
		"connection reset",
		"no such host",
		"dns lookup",
		"i/o timeout",
		"tls handshake",
		"eof",
		"broken pipe",
	}
	lower := strings.ToLower(msg)
	for _, p := range networkPatterns {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

// BackoffConfig controls exponential backoff with jitter.
type BackoffConfig struct {
	InitialMs int     // starting delay in milliseconds (default 500)
	MaxMs     int     // maximum delay cap in milliseconds (default 5000)
	JitterMin float64 // minimum jitter multiplier (default 0.8)
	JitterMax float64 // maximum jitter multiplier (default 1.2)
}

// DefaultBackoffConfig returns sensible defaults.
func DefaultBackoffConfig() BackoffConfig {
	return BackoffConfig{
		InitialMs: 500,
		MaxMs:     5000,
		JitterMin: 0.8,
		JitterMax: 1.2,
	}
}

// Duration calculates the backoff duration for a given attempt number (0-indexed).
// Formula: min(initial * 2^attempt, max) * jitter(min, max)
func (b BackoffConfig) Duration(attempt int) time.Duration {
	initial := b.InitialMs
	if initial <= 0 {
		initial = 500
	}
	maxMs := b.MaxMs
	if maxMs <= 0 {
		maxMs = 5000
	}
	jitterMin := b.JitterMin
	if jitterMin <= 0 {
		jitterMin = 0.8
	}
	jitterMax := b.JitterMax
	if jitterMax < jitterMin {
		jitterMax = 1.2
	}

	base := float64(initial) * math.Pow(2, float64(attempt))
	if base > float64(maxMs) {
		base = float64(maxMs)
	}

	jitter := jitterMin + rand.Float64()*(jitterMax-jitterMin)
	return time.Duration(base*jitter) * time.Millisecond
}

// RetryConfig controls retry behavior for model proxy calls.
type RetryConfig struct {
	MaxRetries    int           `yaml:"max_retries" json:"max_retries"`       // additional attempts after first failure (default 2)
	Backoff       BackoffConfig `yaml:"backoff" json:"backoff"`
	TTFTTimeoutMs int           `yaml:"ttft_timeout_ms" json:"ttft_timeout_ms"` // time-to-first-token cutoff for streaming (0 = disabled)
}

// DefaultRetryConfig returns sensible defaults.
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries: 2,
		Backoff:    DefaultBackoffConfig(),
	}
}

// requestDeadKeys tracks keys marked dead for the duration of a single request.
// Not shared across requests — prevents retrying known-bad keys within one call.
type requestDeadKeys struct {
	dead map[string]bool
}

func newRequestDeadKeys() *requestDeadKeys {
	return &requestDeadKeys{dead: make(map[string]bool)}
}

func (d *requestDeadKeys) MarkDead(credID string) {
	d.dead[credID] = true
}

func (d *requestDeadKeys) IsDead(credID string) bool {
	return d.dead[credID]
}
