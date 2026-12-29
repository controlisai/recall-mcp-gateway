package detect

import (
	"regexp"
)

// PHI Patterns — Protected Health Information
// These patterns detect high-confidence healthcare-specific PII.
// These are most relevant for healthcare and medical deployments.

func icd10Validator(match string) bool {
	// ICD-10 codes start with A-T, V-Z (not U in certain positions)
	// This validator checks that the code is plausible (first char is valid chapter)
	if len(match) == 0 {
		return false
	}
	ch := match[0]
	// Valid first characters for ICD-10: A-T, V-Z (U is rarely used)
	return (ch >= 'A' && ch <= 'T') || (ch >= 'V' && ch <= 'Z') ||
		(ch >= 'a' && ch <= 't') || (ch >= 'v' && ch <= 'z')
}

// PHIPatterns are the built-in PHI (Protected Health Information) pattern definitions.
// These are specific to healthcare and should be enabled only for medical deployments.
var PHIPatterns = []PatternDef{
	{
		Name:        "npi",
		Category:    "phi",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`\b\d{10}\b`),
		Validate:    luhnValidateFunc,
		Confidence:  1.0,
		Description: "National Provider Identifier (10 digits with Luhn check)",
	},
	{
		Name:        "dea_number",
		Category:    "phi",
		Severity:    "high",
		Pattern:     regexp.MustCompile(`\b[ABCDEFGHMPRSabcdefghmprs][A-Z9]\d{7}\b`),
		Confidence:  1.0,
		Description: "DEA (Drug Enforcement Administration) number",
	},
	{
		Name:        "mbi",
		Category:    "phi",
		Severity:    "critical",
		Pattern:     regexp.MustCompile(`\b\d[A-Z][A-Z0-9]\d[A-Z][A-Z0-9]\d{3}[A-Z]{2}\d\b`),
		Confidence:  1.0,
		Description: "Medicare Beneficiary Identifier (11-character format)",
	},
	{
		Name:        "icd10_code",
		Category:    "phi",
		Severity:    "warning",
		Pattern:     regexp.MustCompile(`\b[A-TV-Z]\d{2}\.?\d{0,4}\b`),
		Validate:    icd10Validator,
		Confidence:  0.6, // Opt-in; many false positives possible
		Description: "ICD-10 diagnosis code (medical classification)",
	},
}
