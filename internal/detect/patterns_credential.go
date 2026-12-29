package detect

import (
	"regexp"
)

// Credential Patterns — API Keys, Tokens, Passwords, and Authentication Material
// These patterns detect secrets and credentials that could be used to access systems.

func jwtValidator(match string) bool {
	// JWT tokens should have high entropy (real tokens are random)
	// Extract just the payload part (second segment)
	parts := 0
	for _, ch := range match {
		if ch == '.' {
			parts++
		}
	}
	if parts != 2 {
		return false // Not a 3-part JWT
	}
	// Check entropy of the token (3.5+ bits/char is high entropy)
	return isHighEntropy(match, 3.5)
}

// CredentialPatterns are the built-in credential pattern definitions.
// These detect API keys, tokens, passwords, and other authentication material.
var CredentialPatterns = []PatternDef{
	{
		Name:        "bearer_token",
		Category:    "credential",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`\bBearer\s+[A-Za-z0-9\-._~+/]{20,}\b`),
		Confidence:  1.0,
		Description: "OAuth Bearer token (requires 'Bearer' prefix + 20+ chars)",
	},
	{
		Name:        "aws_key",
		Category:    "credential",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
		Confidence:  1.0,
		Description: "AWS access key ID (AKIA prefix + 16 alphanumerics)",
	},
	{
		Name:        "private_key",
		Category:    "credential",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`-----BEGIN (RSA |EC )?PRIVATE KEY-----`),
		Confidence:  1.0,
		Description: "Private key (PEM format with unmistakable header)",
	},
	{
		Name:        "google_api_key",
		Category:    "credential",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`AIza[0-9A-Za-z\-_]{35}`),
		Confidence:  1.0,
		Description: "Google Cloud API key (AIza prefix + 35 alphanumerics)",
	},
	{
		Name:        "github_token",
		Category:    "credential",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`\bghp_[A-Za-z0-9]{36}\b`),
		Confidence:  1.0,
		Description: "GitHub personal access token (ghp_ prefix + 36 alphanumerics)",
	},
	{
		Name:        "slack_token",
		Category:    "credential",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9\-]{10,}\b`),
		Confidence:  1.0,
		Description: "Slack API token (xox* prefix; bot/app/user tokens)",
	},
	{
		Name:        "stripe_key",
		Category:    "credential",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`\bsk_live_[0-9a-zA-Z]{24}\b`),
		Confidence:  1.0,
		Description: "Stripe secret API key (sk_live_ prefix + 24 chars)",
	},
	{
		Name:        "database_url",
		Category:    "credential",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`(postgres|postgresql|mysql|mongodb|redis|mssql)://[^:\s]+:[^@\s]{6,}@[^\s]+`),
		Confidence:  1.0,
		Description: "Database connection URL with embedded credentials (requires 6+ char password)",
	},
	{
		Name:        "jwt_token",
		Category:    "credential",
		Severity:    "high",
		Pattern:     regexp.MustCompile(`eyJ[A-Za-z0-9\-_=]{10,}\.[A-Za-z0-9\-_=]{10,}\.[A-Za-z0-9\-_.+/=]{10,}`),
		Validate:    jwtValidator,
		Confidence:  1.0,
		Description: "JWT token (high entropy validation to avoid documentation examples)",
	},
}
