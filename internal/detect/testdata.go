package detect

import "strings"

// KnownTestValues are well-known test, demo, and example values that should never fire signals.
// These are values from documentation, test suites, and known examples that match PII patterns
// but are not actual sensitive data.
var KnownTestValues = map[string]bool{
	// SSN test values
	"123-45-6789":   true,
	"123456789":     true,
	"111-11-1111":   true,
	"111111111":     true,

	// Credit card test values (Visa, Mastercard, Amex, Discover)
	"4111111111111111":    true, // Visa
	"4111-1111-1111-1111": true,
	"5555555555554444":    true, // Mastercard
	"5555-5555-5555-4444": true,
	"378282246310005":     true, // Amex
	"3782-822463-10005":   true,
	"6011111111111117":    true, // Discover
	"6011-1111-1111-1117": true,

	// AWS example from documentation
	"AKIAIOSFODNN7EXAMPLE": true,

	// Generic examples
	"example":     true,
	"test":        true,
	"demo":        true,
	"placeholder": true,

	// Email examples
	"user@example.com":    true,
	"admin@test.com":      true,
	"test@example.org":    true,
	"demo@example.local":  true,
	"nobody@localhost":    true,

	// Phone examples
	"123-456-7890":       true,
	"(123) 456-7890":     true,
	"555-1212":           true,
	"555-0100":           true,
	"000-000-0000":       true,
	"111-111-1111":       true,
	"999-999-9999":       true,
}

// isKnownTestValue checks if a string matches a known test/demo value.
// Returns true if the value is in the KnownTestValues map (after normalization).
//
// Normalization:
// - Convert to lowercase
// - Strip whitespace, dashes, parentheses, periods
// - Trim leading/trailing whitespace
func isKnownTestValue(s string) bool {
	if s == "" {
		return false
	}

	// Normalize: lowercase, remove spaces, dashes, parens, dots
	normalized := strings.ToLower(s)
	normalized = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '-', '(', ')', '.', '_':
			return -1 // Drop these characters
		default:
			return r
		}
	}, normalized)
	normalized = strings.TrimSpace(normalized)

	return KnownTestValues[normalized]
}
