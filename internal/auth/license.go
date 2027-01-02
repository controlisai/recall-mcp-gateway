package auth

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
)

// License holds decoded license claims.
type License struct {
	TenantID  string         `json:"sub"`
	Tier      string         `json:"tier"`
	Features  []string       `json:"features"`
	Limits    LicenseLimits  `json:"limits"`
	IssuedAt  time.Time      `json:"iat_time"`
	ExpiresAt time.Time      `json:"exp_time"`
	IsGrace   bool           `json:"is_grace"` // true if in 30-day grace period
}

// LicenseLimits holds usage limits from the license.
type LicenseLimits struct {
	MaxAgents int `json:"max_agents"`
	MaxTeams  int `json:"max_teams"`
	MaxUsers  int `json:"max_users"`
}

// LicenseStatus is returned by the license status API.
type LicenseStatus struct {
	Valid         bool          `json:"valid"`
	Tier          string        `json:"tier"`
	Features      []string      `json:"features"`
	Limits        LicenseLimits `json:"limits"`
	ExpiresAt     string        `json:"expires_at,omitempty"`
	IsGrace       bool          `json:"is_grace"`
	DaysRemaining int           `json:"days_remaining"`
	Message       string        `json:"message,omitempty"`
}

// LicenseManager validates and manages the gateway license.
type LicenseManager struct {
	license   *License
	publicKey *rsa.PublicKey
	graceDays int
}

// NewLicenseManager creates a license manager. Attempts to load a license from:
// 1. licenseFile path (if non-empty)
// 2. RECALL_LICENSE environment variable
// 3. "license.key" in dataDir
// If no license is found, runs in OSS mode (no error).
func NewLicenseManager(licenseFile, dataDir string, publicKeyPEM []byte) *LicenseManager {
	m := &LicenseManager{graceDays: 30}

	// Parse public key if provided
	if len(publicKeyPEM) > 0 {
		key, err := parseRSAPublicKey(publicKeyPEM)
		if err != nil {
			slog.Warn("failed to parse license public key", "error", err)
		} else {
			m.publicKey = key
		}
	}

	// Try to load license
	var raw string
	if licenseFile != "" {
		if data, err := os.ReadFile(licenseFile); err == nil {
			raw = strings.TrimSpace(string(data))
		}
	}
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("RECALL_LICENSE"))
	}
	if raw == "" && dataDir != "" {
		if data, err := os.ReadFile(dataDir + "/license.key"); err == nil {
			raw = strings.TrimSpace(string(data))
		}
	}

	if raw == "" {
		slog.Info("no license found — running in OSS mode")
		return m
	}

	license, err := m.parseLicense(raw)
	if err != nil {
		slog.Warn("invalid license — running in OSS mode", "error", err)
		return m
	}

	m.license = license
	if license.IsGrace {
		slog.Warn("license expired but in grace period",
			"expires_at", license.ExpiresAt, "grace_days_remaining", m.graceDaysRemaining())
	} else {
		slog.Info("enterprise license loaded",
			"tenant", license.TenantID, "tier", license.Tier,
			"expires_at", license.ExpiresAt, "features", license.Features)
	}

	return m
}

// parseLicense decodes and validates a license JWT.
func (m *LicenseManager) parseLicense(raw string) (*License, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid JWT format")
	}

	// Verify signature if public key available
	if m.publicKey != nil {
		signingInput := parts[0] + "." + parts[1]
		signature, err := base64.RawURLEncoding.DecodeString(parts[2])
		if err != nil {
			return nil, fmt.Errorf("decode signature: %w", err)
		}
		hash := sha256.Sum256([]byte(signingInput))
		if err := rsa.VerifyPKCS1v15(m.publicKey, crypto.SHA256, hash[:], signature); err != nil {
			return nil, fmt.Errorf("invalid signature: %w", err)
		}
	}

	// Decode payload
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("decode payload: %w", err)
	}

	var claims struct {
		Sub      string        `json:"sub"`
		Iss      string        `json:"iss"`
		Iat      int64         `json:"iat"`
		Exp      int64         `json:"exp"`
		Tier     string        `json:"tier"`
		Features []string      `json:"features"`
		Limits   LicenseLimits `json:"limits"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, fmt.Errorf("parse claims: %w", err)
	}

	license := &License{
		TenantID:  claims.Sub,
		Tier:      claims.Tier,
		Features:  claims.Features,
		Limits:    claims.Limits,
		IssuedAt:  time.Unix(claims.Iat, 0),
		ExpiresAt: time.Unix(claims.Exp, 0),
	}

	now := time.Now()
	if now.After(license.ExpiresAt) {
		graceEnd := license.ExpiresAt.Add(time.Duration(m.graceDays) * 24 * time.Hour)
		if now.After(graceEnd) {
			return nil, fmt.Errorf("license expired beyond grace period (expired %s)", license.ExpiresAt.Format(time.RFC3339))
		}
		license.IsGrace = true
	}

	return license, nil
}

// IsEnterprise returns true if a valid (or grace-period) enterprise license is loaded.
func (m *LicenseManager) IsEnterprise() bool {
	return m.license != nil
}

// HasFeature checks if a specific feature is enabled in the license.
func (m *LicenseManager) HasFeature(feature string) bool {
	if m.license == nil {
		return false
	}
	for _, f := range m.license.Features {
		if f == feature {
			return true
		}
	}
	return false
}

// CheckLimit verifies a resource count against the license limit.
// Returns nil if within limits or no license (OSS mode has no limits).
func (m *LicenseManager) CheckLimit(resource string, count int) error {
	if m.license == nil {
		return nil // OSS mode — no limits
	}
	switch resource {
	case "agents":
		if m.license.Limits.MaxAgents > 0 && count >= m.license.Limits.MaxAgents {
			return fmt.Errorf("agent limit reached (%d/%d)", count, m.license.Limits.MaxAgents)
		}
	case "teams":
		if m.license.Limits.MaxTeams > 0 && count >= m.license.Limits.MaxTeams {
			return fmt.Errorf("team limit reached (%d/%d)", count, m.license.Limits.MaxTeams)
		}
	case "users":
		if m.license.Limits.MaxUsers > 0 && count >= m.license.Limits.MaxUsers {
			return fmt.Errorf("user limit reached (%d/%d)", count, m.license.Limits.MaxUsers)
		}
	}
	return nil
}

// Status returns the current license status for the API/dashboard.
func (m *LicenseManager) Status() LicenseStatus {
	if m.license == nil {
		return LicenseStatus{
			Valid:   false,
			Tier:    "oss",
			Message: "No license — running in OSS mode. All detection and governance features are active.",
		}
	}

	remaining := m.graceDaysRemaining()
	status := LicenseStatus{
		Valid:         true,
		Tier:          m.license.Tier,
		Features:      m.license.Features,
		Limits:        m.license.Limits,
		ExpiresAt:     m.license.ExpiresAt.Format(time.RFC3339),
		IsGrace:       m.license.IsGrace,
		DaysRemaining: remaining,
	}

	if m.license.IsGrace {
		status.Message = fmt.Sprintf("License expired. Grace period: %d days remaining.", remaining)
	}

	return status
}

func (m *LicenseManager) graceDaysRemaining() int {
	if m.license == nil {
		return 0
	}
	graceEnd := m.license.ExpiresAt.Add(time.Duration(m.graceDays) * 24 * time.Hour)
	remaining := int(time.Until(graceEnd).Hours() / 24)
	if remaining < 0 {
		return 0
	}
	return remaining
}

// LicenseRequiredHandler returns a 402 handler for gated Enterprise features.
func LicenseRequiredHandler(feature string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusPaymentRequired)
		json.NewEncoder(w).Encode(map[string]string{
			"error":   "enterprise_required",
			"feature": feature,
			"message": fmt.Sprintf("%s requires an Enterprise license", feature),
		})
	}
}

// LicenseStatusHandler returns the license status API handler.
func LicenseStatusHandler(lm *LicenseManager) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(lm.Status())
	})
}

func parseRSAPublicKey(pemData []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(pemData)
	if block == nil {
		return nil, fmt.Errorf("no PEM block found")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	rsaKey, ok := pub.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("not an RSA public key")
	}
	return rsaKey, nil
}
