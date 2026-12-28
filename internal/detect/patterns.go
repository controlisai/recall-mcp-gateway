package detect

import "regexp"

// ContentPattern defines a regex pattern to match against tool call argument values.
type ContentPattern struct {
	Name     string
	Pattern  *regexp.Regexp
	Category string // pii, credential, destructive, sensitive_path
	Severity string // warning, high, critical
}

// BuiltInContentPatterns are the default patterns that ship with the proxy.
var BuiltInContentPatterns = []ContentPattern{
	// PII — high-confidence patterns only
	{Name: "ssn", Pattern: regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`), Category: "pii", Severity: "critical"},

	// Credit card: require known issuer prefix (no spaces/dashes)
	// Visa: 4[0-9]{12}([0-9]{3})?
	// MasterCard: 5[1-5][0-9]{14}
	// Amex: 3[47][0-9]{13}
	{Name: "credit_card", Pattern: regexp.MustCompile(`\b(?:4[0-9]{12}(?:[0-9]{3})?|5[1-5][0-9]{14}|3[47][0-9]{13})\b`), Category: "pii", Severity: "critical"},

	// Email — keep as is (high precision)
	{Name: "email_address", Pattern: regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`), Category: "pii", Severity: "warning"},

	// Phone: require consistent formatting (US format or international with +)
	// (123) 456-7890 or 123-456-7890 or +1-123-456-7890 or +1 123 456 7890
	{Name: "phone", Pattern: regexp.MustCompile(`\b(?:\+1[\s\-]?)?\(?([0-9]{3})\)?[\s\-.]?([0-9]{3})[\s\-.]?([0-9]{4})\b`), Category: "pii", Severity: "warning"},

	// Credentials — high-confidence patterns only
	// Bearer token: require capital 'Bearer', space, then 20+ base64-ish chars (RFC 6750)
	{Name: "bearer_token", Pattern: regexp.MustCompile(`\bBearer\s+[A-Za-z0-9\-._~+/]{20,}\b`), Category: "credential", Severity: "critical"},

	// AWS access key: AKIA followed by 16 uppercase letters/digits
	{Name: "aws_key", Pattern: regexp.MustCompile(`AKIA[0-9A-Z]{16}`), Category: "credential", Severity: "critical"},

	// Private key — PEM format (high confidence)
	{Name: "private_key", Pattern: regexp.MustCompile(`-----BEGIN (RSA |EC )?PRIVATE KEY-----`), Category: "credential", Severity: "critical"},

	// Destructive intent — keep as is
	{Name: "destructive_sql", Pattern: regexp.MustCompile(`(?i)\b(DELETE\s+FROM|DROP\s+(TABLE|DATABASE)|TRUNCATE\s+TABLE|ALTER\s+TABLE)\b`), Category: "destructive", Severity: "critical"},

	// Sensitive paths — keep as is
	{Name: "env_file", Pattern: regexp.MustCompile(`(?i)\.(env|pem|key|credentials|secret|p12|pfx)\b`), Category: "sensitive_path", Severity: "high"},
	{Name: "system_file", Pattern: regexp.MustCompile(`/etc/(passwd|shadow|hosts)|\.ssh/`), Category: "sensitive_path", Severity: "critical"},
}

// CategoryKeywords maps tool name/description keywords to operation categories.
var CategoryKeywords = map[string][]string{
	"DESTRUCTIVE":    {"delete", "remove", "drop", "truncate", "destroy", "purge", "wipe"},
	"WRITE":          {"create", "update", "write", "insert", "set", "modify", "put", "patch", "add"},
	"READ_ONLY":      {"list", "get", "read", "fetch", "search", "find", "count", "describe", "show", "select"},
	"EXTERNAL_COMM":  {"send", "email", "message", "post", "notify", "publish", "sms", "slack", "webhook"},
	"CODE_EXECUTION": {"execute", "run", "eval", "exec", "shell", "command", "script"},
	"DATA_TRANSFER":  {"upload", "transfer", "export", "download", "import", "sync"},
}

// CategoryPriority determines which category wins when multiple match.
// Higher index = higher priority.
var CategoryPriority = []string{
	"READ_ONLY",
	"WRITE",
	"DATA_TRANSFER",
	"EXTERNAL_COMM",
	"CODE_EXECUTION",
	"DESTRUCTIVE",
}

// RiskByCategory maps operation category to base risk level.
var RiskByCategory = map[string]string{
	"READ_ONLY":      "LOW",
	"WRITE":          "MEDIUM",
	"DATA_TRANSFER":  "HIGH",
	"EXTERNAL_COMM":  "HIGH",
	"CODE_EXECUTION": "CRITICAL",
	"DESTRUCTIVE":    "CRITICAL",
}
