package detect

import (
	"regexp"
)

// Sensitive Patterns — Destructive SQL, System Files, and Internal Infrastructure
// These patterns detect risky operations and sensitive system paths.

// SensitivePatterns are the built-in sensitive pattern definitions.
// These detect destructive SQL operations, sensitive file paths, and internal URLs.
var SensitivePatterns = []PatternDef{
	{
		Name:        "destructive_sql",
		Category:    "destructive",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`(?i)\b(DELETE\s+FROM|DROP\s+(TABLE|DATABASE|SCHEMA)|TRUNCATE\s+TABLE|ALTER\s+TABLE\s+DROP)\b`),
		Confidence:  1.0,
		Description: "SQL destructive operation (DELETE, DROP, TRUNCATE, ALTER DROP)",
	},
	{
		Name:        "env_file",
		Category:    "sensitive_path",
		Severity:    "high",
		Pattern:     regexp.MustCompile(`(?i)\.(?:env|pem|key|credentials|secret|p12|pfx)\b`),
		Confidence:  1.0,
		Description: "Sensitive configuration file (.env, .pem, .key, .p12, etc.)",
	},
	{
		Name:        "system_file",
		Category:    "sensitive_path",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`(?:/etc/(?:passwd|shadow|hosts|sudoers)|\.ssh/)`),
		Confidence:  1.0,
		Description: "System configuration file (/etc/passwd, /etc/shadow, ~/.ssh)",
	},
	{
		Name:        "internal_url",
		Category:    "sensitive_path",
		Severity:    "high",
		Pattern:     regexp.MustCompile(`https?://(?:localhost|127\.0\.0\.1|10\.\d{1,3}\.\d{1,3}\.\d{1,3}|192\.168\.\d{1,3}\.\d{1,3}|172\.(?:1[6-9]|2[0-9]|3[01])\.\d{1,3}\.\d{1,3})[:/]`),
		Confidence:  1.0,
		Description: "Internal network URL (localhost, 10.x, 192.168.x, 172.16-31.x — may leak in prompts)",
	},
}
