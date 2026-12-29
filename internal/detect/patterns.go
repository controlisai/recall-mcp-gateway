package detect

// Pattern definitions have been moved to domain-specific files:
// - patterns_pii.go — PII patterns (SSN, credit card, email, phone)
// - patterns_phi.go — PHI patterns (NPI, DEA, MBI, ICD-10)
// - patterns_credential.go — Credential patterns (tokens, API keys, DB URLs)
// - patterns_sensitive.go — Sensitive paths and destructive operations
//
// This file retains the tool classification constants used by the Profiler.
// The old BuiltInContentPatterns list is no longer used; pattern definitions
// are now organized by domain and composed into DetectorChain.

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
