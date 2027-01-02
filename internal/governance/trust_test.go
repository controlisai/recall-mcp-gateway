package governance

import "testing"

func TestComputeEffectiveTrust(t *testing.T) {
	cfg := DefaultPromotionConfig()

	tests := []struct {
		name     string
		factors  TrustFactors
		expected string
	}{
		{
			name:     "new agent → LOW",
			factors:  TrustFactors{Floor: TrustLow, ComplianceBand: "HEALTHY", AgeDays: 1, SuccessRate: 1.0},
			expected: TrustLow,
		},
		{
			name:     "7 days HEALTHY → MEDIUM",
			factors:  TrustFactors{Floor: TrustLow, ComplianceBand: "HEALTHY", AgeDays: 7, SuccessRate: 0.90},
			expected: TrustMedium,
		},
		{
			name:     "30 days HEALTHY + 95% → HIGH",
			factors:  TrustFactors{Floor: TrustLow, ComplianceBand: "HEALTHY", AgeDays: 30, SuccessRate: 0.96},
			expected: TrustHigh,
		},
		{
			name:     "CRITICAL compliance → demote to LOW",
			factors:  TrustFactors{Floor: TrustLow, ComplianceBand: "CRITICAL", AgeDays: 60, SuccessRate: 0.99},
			expected: TrustLow,
		},
		{
			name:     "floor overrides computed (admin set MEDIUM, computed LOW)",
			factors:  TrustFactors{Floor: TrustMedium, ComplianceBand: "DEGRADED", AgeDays: 1, SuccessRate: 0.5},
			expected: TrustMedium,
		},
		{
			name:     "floor overrides demotion (admin set HIGH)",
			factors:  TrustFactors{Floor: TrustHigh, ComplianceBand: "CRITICAL", AgeDays: 1},
			expected: TrustHigh, // admin floor beats computed demotion
		},
		{
			name:     "30 days but low success rate → only MEDIUM",
			factors:  TrustFactors{Floor: TrustLow, ComplianceBand: "HEALTHY", AgeDays: 30, SuccessRate: 0.80},
			expected: TrustMedium, // meets MEDIUM criteria but not HIGH (success < 0.95)
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ComputeEffectiveTrust(tt.factors, cfg)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}
