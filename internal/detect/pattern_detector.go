package detect

import (
	"fmt"
	"regexp"
)

// ValidateFunc is an optional post-regex validation function.
// It receives a regex match and returns true if the match should be reported as a Signal,
// false if it should be filtered out.
//
// ValidateFunc is used for semantic validation beyond regex:
// - Luhn check for credit cards and NPIs
// - Entropy check for bearer tokens
// - Format validation for specialized types
// - Excluding known test data
type ValidateFunc func(match string) bool

// PatternDef is the definition of a pattern-based detector.
// It combines a regex pattern with optional semantic validation and metadata.
type PatternDef struct {
	// Name is the unique identifier for this pattern (e.g., "ssn", "credit_card", "github_token").
	// Used for deduplication and configuration.
	Name string

	// Category classifies the type of content (pii, phi, credential, destructive, sensitive_path).
	Category string

	// Severity is the reporting level (warning, high, critical).
	Severity string

	// Pattern is the compiled regex to match against text.
	// MUST NOT be nil.
	Pattern *regexp.Regexp

	// Validate is an optional semantic check on matched text.
	// If nil, the regex match alone is sufficient.
	// If non-nil, the match is reported only if Validate(match) returns true.
	Validate ValidateFunc

	// Confidence is the base confidence score (0.0 to 1.0).
	// Used by configuration thresholds to suppress low-confidence signals.
	// Default: 1.0 (always report unless explicitly filtered).
	Confidence float64

	// Description is a human-readable explanation of what this pattern detects.
	// Shown in admin API responses (/admin/v1/detection/patterns).
	Description string
}

// PatternDetector implements Detector using regex patterns with optional validation.
type PatternDetector struct {
	def PatternDef
}

// NewPatternDetector creates a new Detector from a PatternDef.
func NewPatternDetector(def PatternDef) *PatternDetector {
	if def.Pattern == nil {
		panic("PatternDef.Pattern is nil")
	}
	if def.Confidence <= 0 {
		def.Confidence = 1.0
	}
	return &PatternDetector{def: def}
}

// Name implements Detector.
func (p *PatternDetector) Name() string {
	return p.def.Name
}

// Category implements Detector.
func (p *PatternDetector) Category() string {
	return p.def.Category
}

// Detect implements Detector.
// Runs the regex and applies optional validation, returning signals for matches.
func (p *PatternDetector) Detect(text string) []Signal {
	if text == "" {
		return nil
	}

	var signals []Signal

	// Find all matches
	matches := p.def.Pattern.FindAllString(text, -1)
	if len(matches) == 0 {
		return nil
	}

	seen := make(map[string]bool)
	for _, match := range matches {
		// Skip if we've already reported this exact match
		if seen[match] {
			continue
		}

		// Apply optional semantic validation
		if p.def.Validate != nil && !p.def.Validate(match) {
			continue // Validation rejected this match
		}

		seen[match] = true

		// Truncate match detail to 50 chars to avoid logging full PII
		detail := match
		if len(detail) > 50 {
			detail = detail[:50] + "..."
		}

		signals = append(signals, Signal{
			Name:       p.def.Name,
			Category:   p.def.Category,
			Severity:   p.def.Severity,
			Message:    fmt.Sprintf("%s detected: %s", p.def.Name, p.def.Category),
			Detail:     detail,
			Confidence: p.def.Confidence,
		})
	}

	return signals
}
