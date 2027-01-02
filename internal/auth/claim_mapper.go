package auth

import (
	"strings"
)

// ClaimMappingConfig configures how SSO claims map to Recall roles.
type ClaimMappingConfig struct {
	RoleClaim   string        `yaml:"role_claim" json:"role_claim"`     // claim name to check (e.g., "groups")
	Rules       []MappingRule `yaml:"rules" json:"rules"`               // ordered, first-match-wins
	DefaultRole string        `yaml:"default_role" json:"default_role"` // fallback when no rule matches
}

// MappingRule maps a claim value to a role.
type MappingRule struct {
	ClaimValue string `yaml:"claim_value" json:"claim_value"` // exact match or wildcard (e.g., "gateway-*")
	Role       string `yaml:"role" json:"role"`                // role ID to assign
}

// ClaimMapper resolves a user's role from SSO claims.
type ClaimMapper struct {
	roleClaim   string
	rules       []MappingRule
	defaultRole string
}

// NewClaimMapper creates a claim mapper from configuration.
func NewClaimMapper(cfg ClaimMappingConfig) *ClaimMapper {
	defaultRole := cfg.DefaultRole
	if defaultRole == "" {
		defaultRole = "viewer"
	}
	return &ClaimMapper{
		roleClaim:   cfg.RoleClaim,
		rules:       cfg.Rules,
		defaultRole: defaultRole,
	}
}

// ResolveRole determines the role from OIDC claims using first-match-wins rules.
func (m *ClaimMapper) ResolveRole(claims map[string]interface{}) string {
	if m.roleClaim == "" || len(m.rules) == 0 {
		return m.defaultRole
	}

	claimValue, ok := claims[m.roleClaim]
	if !ok {
		return m.defaultRole
	}

	// Extract claim values as string slice (handles string, []interface{}, []string)
	values := extractStringValues(claimValue)
	if len(values) == 0 {
		return m.defaultRole
	}

	// First-match-wins: check each rule against claim values
	for _, rule := range m.rules {
		for _, v := range values {
			if matchClaimValue(rule.ClaimValue, v) {
				return rule.Role
			}
		}
	}

	return m.defaultRole
}

// extractStringValues converts a claim value to a string slice.
func extractStringValues(v interface{}) []string {
	switch val := v.(type) {
	case string:
		return []string{val}
	case []interface{}:
		var result []string
		for _, item := range val {
			if s, ok := item.(string); ok {
				result = append(result, s)
			}
		}
		return result
	case []string:
		return val
	default:
		return nil
	}
}

// matchClaimValue checks if a claim value matches a rule pattern.
// Supports exact match and wildcard suffix (e.g., "gateway-*" matches "gateway-admins").
func matchClaimValue(pattern, value string) bool {
	if strings.HasSuffix(pattern, "*") {
		prefix := strings.TrimSuffix(pattern, "*")
		return strings.HasPrefix(value, prefix)
	}
	return pattern == value
}
