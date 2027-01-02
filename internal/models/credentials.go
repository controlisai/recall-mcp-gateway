package models

import (
	"context"
	"log/slog"
	"math/rand"
	"sync"
	"time"
)

// credentialOverrideKey is the context key for credential override.
type credentialOverrideKeyType struct{}

// CredentialOverrideKey is used to pass a credential via context to adapters.
var CredentialOverrideKey = credentialOverrideKeyType{}

// CredentialFromContext returns the override API key from context, or empty.
func CredentialFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(CredentialOverrideKey).(string); ok {
		return v
	}
	return ""
}

// ProviderCredential is a single API key for a provider.
type ProviderCredential struct {
	ID           string    `json:"id"`
	ProviderName string    `json:"provider_name"`
	Label        string    `json:"label"`          // human-readable label (e.g., "prod-key-1")
	APIKey       string    `json:"-"`              // never in JSON responses
	KeyHash      string    `json:"key_set"`        // SHA-256 presence indicator
	Weight       int       `json:"weight"`         // relative weight for round-robin (default 1)
	Enabled      bool      `json:"enabled"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// CredentialPool manages weighted round-robin key selection per provider.
type CredentialPool struct {
	mu          sync.RWMutex
	credentials map[string][]ProviderCredential // provider → credentials
	rateLimited map[string]time.Time            // credID → rate-limited until
	callCounts  map[string]int64                // credID → total calls (for usage tracking)
}

// NewCredentialPool creates an empty credential pool.
func NewCredentialPool() *CredentialPool {
	return &CredentialPool{
		credentials: make(map[string][]ProviderCredential),
		rateLimited: make(map[string]time.Time),
		callCounts:  make(map[string]int64),
	}
}

// LoadCredentials replaces all credentials for a provider.
func (p *CredentialPool) LoadCredentials(providerName string, creds []ProviderCredential) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.credentials[providerName] = creds
}

// LoadAll replaces all credentials grouped by provider.
func (p *CredentialPool) LoadAll(allCreds []ProviderCredential) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.credentials = make(map[string][]ProviderCredential)
	for _, c := range allCreds {
		p.credentials[c.ProviderName] = append(p.credentials[c.ProviderName], c)
	}
}

// HasCredentials returns true if the provider has multiple credentials configured.
func (p *CredentialPool) HasCredentials(providerName string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	creds := p.credentials[providerName]
	return len(creds) > 0
}

// SelectCredential picks a credential using weighted round-robin, skipping rate-limited keys.
// Returns empty string if no credentials available (use provider's default key).
func (p *CredentialPool) SelectCredential(providerName string) (credID string, apiKey string) {
	return p.SelectCredentialWithOptions(providerName, "", nil)
}

// SelectCredentialWithOptions picks a credential with optional preference and dead-key exclusion.
// preferredCredID: if non-empty and available, this credential is returned (for session affinity).
// deadKeys: if non-nil, credentials in this set are skipped (for per-request key rotation).
func (p *CredentialPool) SelectCredentialWithOptions(providerName, preferredCredID string, deadKeys *requestDeadKeys) (credID string, apiKey string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	creds := p.credentials[providerName]
	if len(creds) == 0 {
		return "", ""
	}

	now := time.Now()

	// If preferred credential is available and not dead/rate-limited, use it
	if preferredCredID != "" {
		for _, c := range creds {
			if c.ID != preferredCredID || !c.Enabled || c.APIKey == "" {
				continue
			}
			if deadKeys != nil && deadKeys.IsDead(c.ID) {
				break // preferred is dead for this request
			}
			if until, ok := p.rateLimited[c.ID]; ok && now.Before(until) {
				break // preferred is rate-limited
			}
			p.callCounts[c.ID]++
			return c.ID, c.APIKey
		}
	}

	// Build weighted pool of available credentials
	type candidate struct {
		cred   ProviderCredential
		weight int
	}
	var available []candidate
	totalWeight := 0
	for _, c := range creds {
		if !c.Enabled {
			continue
		}
		// Skip dead keys (per-request exclusion)
		if deadKeys != nil && deadKeys.IsDead(c.ID) {
			continue
		}
		// Skip rate-limited keys (cooldown: 60s)
		if until, ok := p.rateLimited[c.ID]; ok && now.Before(until) {
			continue
		}
		w := c.Weight
		if w <= 0 {
			w = 1
		}
		available = append(available, candidate{cred: c, weight: w})
		totalWeight += w
	}

	if len(available) == 0 {
		// All rate-limited or dead — use the first enabled key anyway (best effort)
		for _, c := range creds {
			if c.Enabled && c.APIKey != "" {
				p.callCounts[c.ID]++
				return c.ID, c.APIKey
			}
		}
		return "", ""
	}

	// Weighted random selection
	r := rand.Intn(totalWeight)
	cumulative := 0
	for _, c := range available {
		cumulative += c.weight
		if r < cumulative {
			p.callCounts[c.cred.ID]++
			return c.cred.ID, c.cred.APIKey
		}
	}

	// Fallback (shouldn't reach here)
	last := available[len(available)-1]
	p.callCounts[last.cred.ID]++
	return last.cred.ID, last.cred.APIKey
}

// MarkRateLimited marks a credential as rate-limited for 60 seconds.
func (p *CredentialPool) MarkRateLimited(credID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rateLimited[credID] = time.Now().Add(60 * time.Second)
	slog.Warn("credential rate-limited", "credential", credID)
}

// RecordSuccess clears rate-limit status for a credential.
func (p *CredentialPool) RecordSuccess(credID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.rateLimited, credID)
}

// CallCounts returns call counts per credential ID.
func (p *CredentialPool) CallCounts() map[string]int64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make(map[string]int64, len(p.callCounts))
	for k, v := range p.callCounts {
		out[k] = v
	}
	return out
}

// CredentialsForProvider returns credentials for a provider (redacted — no API keys).
func (p *CredentialPool) CredentialsForProvider(providerName string) []ProviderCredential {
	p.mu.RLock()
	defer p.mu.RUnlock()
	creds := p.credentials[providerName]
	out := make([]ProviderCredential, len(creds))
	for i, c := range creds {
		c.APIKey = "" // redact
		out[i] = c
	}
	return out
}
