// Package governance contains trust level computation logic.
package governance

import "time"

// TrustLevel constants.
const (
	TrustLow    = "LOW"
	TrustMedium = "MEDIUM"
	TrustHigh   = "HIGH"
)

// TrustFactors holds the inputs for trust level computation.
type TrustFactors struct {
	Floor          string  // admin-set minimum: LOW, MEDIUM, HIGH
	ComplianceBand string  // HEALTHY, DEGRADED, AT_RISK, CRITICAL
	DriftBand      string  // NOMINAL, ELEVATED, HIGH, CRITICAL
	AgeDays        int     // days since agent registration
	SuccessRate    float64 // 0.0-1.0 (ratio of successful decisions)
}

// PromotionConfig holds the thresholds for trust promotion/demotion.
type PromotionConfig struct {
	MediumMinAgeDays     int     `json:"medium_min_age_days"`
	MediumComplianceBand string  `json:"medium_compliance_band"`
	HighMinAgeDays       int     `json:"high_min_age_days"`
	HighComplianceBand   string  `json:"high_compliance_band"`
	HighMinSuccessRate   float64 `json:"high_min_success_rate"`
	DemoteBands          []string `json:"demote_bands"` // compliance bands that trigger demotion
}

// DefaultPromotionConfig returns the default trust progression rules.
func DefaultPromotionConfig() PromotionConfig {
	return PromotionConfig{
		MediumMinAgeDays:     7,
		MediumComplianceBand: "HEALTHY",
		HighMinAgeDays:       30,
		HighComplianceBand:   "HEALTHY",
		HighMinSuccessRate:   0.95,
		DemoteBands:          []string{"CRITICAL"},
	}
}

// ComputeEffectiveTrust calculates the effective trust level.
// Result = max(admin floor, computed level).
func ComputeEffectiveTrust(factors TrustFactors, config PromotionConfig) string {
	computed := computeFromFactors(factors, config)
	return maxTrust(factors.Floor, computed)
}

func computeFromFactors(f TrustFactors, cfg PromotionConfig) string {
	// Check demotion triggers first
	for _, band := range cfg.DemoteBands {
		if f.ComplianceBand == band {
			return TrustLow
		}
	}

	// Check HIGH promotion
	if f.AgeDays >= cfg.HighMinAgeDays &&
		f.ComplianceBand == cfg.HighComplianceBand &&
		f.SuccessRate >= cfg.HighMinSuccessRate {
		return TrustHigh
	}

	// Check MEDIUM promotion
	if f.AgeDays >= cfg.MediumMinAgeDays &&
		f.ComplianceBand == cfg.MediumComplianceBand {
		return TrustMedium
	}

	return TrustLow
}

func maxTrust(a, b string) string {
	if trustOrder(a) >= trustOrder(b) {
		return a
	}
	return b
}

func trustOrder(level string) int {
	switch level {
	case TrustHigh:
		return 3
	case TrustMedium:
		return 2
	case TrustLow:
		return 1
	default:
		return 0
	}
}

// DaysSince returns the number of days between the given time and now.
func DaysSince(t time.Time) int {
	if t.IsZero() {
		return 0
	}
	return int(time.Since(t).Hours() / 24)
}
