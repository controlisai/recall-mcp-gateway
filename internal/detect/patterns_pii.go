package detect

import (
	"regexp"
	"strings"
)

// PII Patterns — Personally Identifiable Information
// These patterns detect high-confidence PII including SSN, credit cards, email, and phone numbers.

func emailValidator(match string) bool {
	// Reject well-known test domains and local addresses
	lower := strings.ToLower(match)
	testDomains := []string{
		"@example.com", "@example.org", "@example.net",
		"@test.com", "@test.org", "@test.local",
		"@demo.com", "@localhost",
		"@127.0.0.1", "@internal.",
	}
	for _, domain := range testDomains {
		if strings.Contains(lower, domain) {
			return false
		}
	}
	return true
}

func phoneValidator(match string) bool {
	// Reject sequences of all same digits (000-000-0000, 111-111-1111, etc.)
	normalized := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, match)

	if len(normalized) == 0 {
		return false
	}

	// Check if all digits are the same
	firstDigit := normalized[0]
	for i := 1; i < len(normalized); i++ {
		if normalized[i] != firstDigit {
			return true // Different digits found, valid phone
		}
	}

	return false // All same digit, reject (000-000-0000)
}

// PIIPatterns are the built-in PII pattern definitions.
// These are high-confidence patterns that rarely produce false positives.
var PIIPatterns = []PatternDef{
	{
		Name:        "ssn",
		Category:    "pii",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`),
		Confidence:  1.0,
		Description: "US Social Security Number (XXX-XX-XXXX format)",
	},
	{
		Name:       "credit_card",
		Category:   "pii",
		Severity:   "critical",
		Pattern:    regexp.MustCompile(`\b(?:4[0-9]{12}(?:[0-9]{3})?|5[1-5][0-9]{14}|3[47][0-9]{13})\b`),
		Validate:   luhnValidateFunc,
		Confidence: 1.0,
		Description: "Credit card number (Visa/Mastercard/Amex with Luhn validation)",
	},
	{
		Name:        "email_address",
		Category:    "pii",
		Severity:    "warning",
		Pattern:     regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`),
		Validate:    emailValidator,
		Confidence:  0.75, // Below default 0.7 threshold; admin can lower to include
		Description: "Email address (with exclusion of test/example domains)",
	},
	{
		Name:        "phone_us",
		Category:    "pii",
		Severity:    "warning",
		Pattern:     regexp.MustCompile(`\b\(?\d{3}\)?[\s\-\.]\d{3}[\s\-\.]\d{4}\b`),
		Validate:    phoneValidator,
		Confidence:  0.75, // Below default threshold
		Description: "US phone number (with rejection of sequential same-digits)",
	},
}
