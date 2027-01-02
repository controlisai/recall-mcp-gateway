package models

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestClassifyError_ProviderError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected FailureClass
	}{
		{
			name:     "429 is rate limited",
			err:      &ProviderError{StatusCode: http.StatusTooManyRequests, Provider: "openai"},
			expected: FailureRateLimited,
		},
		{
			name:     "401 is permanent key",
			err:      &ProviderError{StatusCode: http.StatusUnauthorized, Provider: "openai"},
			expected: FailurePermanentKey,
		},
		{
			name:     "403 is permanent key",
			err:      &ProviderError{StatusCode: http.StatusForbidden, Provider: "anthropic"},
			expected: FailurePermanentKey,
		},
		{
			name:     "402 quota exhausted is permanent key",
			err:      &ProviderError{StatusCode: http.StatusPaymentRequired, Provider: "openai"},
			expected: FailurePermanentKey,
		},
		{
			name:     "404 model not found is permanent key",
			err:      &ProviderError{StatusCode: http.StatusNotFound, Provider: "openai"},
			expected: FailurePermanentKey,
		},
		{
			name:     "400 bad request is permanent request",
			err:      &ProviderError{StatusCode: http.StatusBadRequest, Provider: "openai", Body: "invalid parameters"},
			expected: FailurePermanentRequest,
		},
		{
			name:     "400 with content_filter is content filtered",
			err:      &ProviderError{StatusCode: http.StatusBadRequest, Provider: "openai", Body: "content_filter triggered"},
			expected: FailureContentFiltered,
		},
		{
			name:     "400 with content_policy is content filtered",
			err:      &ProviderError{StatusCode: http.StatusBadRequest, Provider: "anthropic", Body: "content_policy_violation"},
			expected: FailureContentFiltered,
		},
		{
			name:     "413 too large is permanent request",
			err:      &ProviderError{StatusCode: http.StatusRequestEntityTooLarge, Provider: "openai"},
			expected: FailurePermanentRequest,
		},
		{
			name:     "422 unprocessable is permanent request",
			err:      &ProviderError{StatusCode: http.StatusUnprocessableEntity, Provider: "openai"},
			expected: FailurePermanentRequest,
		},
		{
			name:     "500 is transient",
			err:      &ProviderError{StatusCode: http.StatusInternalServerError, Provider: "openai"},
			expected: FailureTransient,
		},
		{
			name:     "502 is transient",
			err:      &ProviderError{StatusCode: http.StatusBadGateway, Provider: "openai"},
			expected: FailureTransient,
		},
		{
			name:     "503 is transient",
			err:      &ProviderError{StatusCode: http.StatusServiceUnavailable, Provider: "openai"},
			expected: FailureTransient,
		},
		{
			name:     "529 overloaded is transient",
			err:      &ProviderError{StatusCode: 529, Provider: "anthropic"},
			expected: FailureTransient,
		},
		{
			name:     "insufficient_quota in body is permanent key",
			err:      &ProviderError{StatusCode: 200, Body: "insufficient_quota for this model"},
			expected: FailurePermanentKey,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyError(tt.err, 0, "")
			if got != tt.expected {
				t.Errorf("ClassifyError() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestClassifyError_NetworkErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"connection refused", fmt.Errorf("dial tcp: connection refused")},
		{"dns failure", fmt.Errorf("dns lookup failed: no such host")},
		{"timeout", fmt.Errorf("context deadline exceeded: i/o timeout")},
		{"tls error", fmt.Errorf("tls handshake failed")},
		{"eof", fmt.Errorf("unexpected EOF")},
		{"connection reset", fmt.Errorf("read: connection reset by peer")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyError(tt.err, 0, "")
			if got != FailureTransient {
				t.Errorf("ClassifyError(%q) = %v, want FailureTransient", tt.err, got)
			}
		})
	}
}

func TestBackoffConfig_Duration(t *testing.T) {
	cfg := BackoffConfig{
		InitialMs: 500,
		MaxMs:     5000,
		JitterMin: 1.0, // disable jitter for deterministic tests
		JitterMax: 1.0,
	}

	tests := []struct {
		attempt  int
		minMs    int // allow small tolerance for float math
		maxMs    int
	}{
		{0, 490, 510},     // 500 * 2^0 = 500
		{1, 990, 1010},    // 500 * 2^1 = 1000
		{2, 1990, 2010},   // 500 * 2^2 = 2000
		{3, 3990, 4010},   // 500 * 2^3 = 4000
		{4, 4990, 5010},   // 500 * 2^4 = 8000 → capped at 5000
		{10, 4990, 5010},  // still capped
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("attempt_%d", tt.attempt), func(t *testing.T) {
			got := cfg.Duration(tt.attempt)
			minDur := time.Duration(tt.minMs) * time.Millisecond
			maxDur := time.Duration(tt.maxMs) * time.Millisecond
			if got < minDur || got > maxDur {
				t.Errorf("Duration(%d) = %v, want between %v and %v", tt.attempt, got, minDur, maxDur)
			}
		})
	}
}

func TestBackoffConfig_DurationWithJitter(t *testing.T) {
	cfg := DefaultBackoffConfig()

	// With jitter, duration should be within [initial*0.8, initial*1.2] for attempt 0
	for i := 0; i < 100; i++ {
		d := cfg.Duration(0)
		minExpected := 400 * time.Millisecond  // 500 * 0.8
		maxExpected := 600 * time.Millisecond  // 500 * 1.2
		if d < minExpected || d > maxExpected {
			t.Errorf("Duration(0) = %v, want between %v and %v", d, minExpected, maxExpected)
		}
	}
}

func TestBackoffConfig_DefaultsOnZero(t *testing.T) {
	cfg := BackoffConfig{} // all zero values
	d := cfg.Duration(0)
	// Should use defaults: initial=500, jitter [0.8, 1.2]
	if d < 400*time.Millisecond || d > 600*time.Millisecond {
		t.Errorf("Duration(0) with zero config = %v, want ~500ms", d)
	}
}

func TestRequestDeadKeys(t *testing.T) {
	dk := newRequestDeadKeys()

	if dk.IsDead("key1") {
		t.Error("key1 should not be dead initially")
	}

	dk.MarkDead("key1")
	if !dk.IsDead("key1") {
		t.Error("key1 should be dead after marking")
	}

	if dk.IsDead("key2") {
		t.Error("key2 should not be dead")
	}
}

func TestFailureClass_String(t *testing.T) {
	tests := []struct {
		class    FailureClass
		expected string
	}{
		{FailureTransient, "transient"},
		{FailureRateLimited, "rate_limited"},
		{FailurePermanentKey, "permanent_key"},
		{FailurePermanentRequest, "permanent_request"},
		{FailureContentFiltered, "content_filtered"},
		{FailureClass(99), "unknown"},
	}

	for _, tt := range tests {
		if got := tt.class.String(); got != tt.expected {
			t.Errorf("%d.String() = %q, want %q", tt.class, got, tt.expected)
		}
	}
}
