package detect

// Detector is the fundamental interface all detection implementations must satisfy.
// Each Detector is responsible for identifying a specific pattern or class of risky content.
// Implementations are single-purpose: regex-based, entropy-based, semantic, etc.
//
// Detector implementations MUST be goroutine-safe and stateless.
// They MAY be called concurrently from multiple goroutines.
type Detector interface {
	// Name returns the unique identifier for this detector (e.g., "ssn", "npi", "github_token").
	Name() string

	// Category returns the classification of content this detector finds.
	// Categories: "pii", "phi", "credential", "destructive", "sensitive_path"
	Category() string

	// Detect scans a single text string and returns zero or more Signals.
	// If no matches are found, returns an empty slice (not nil).
	// The input text is normalized (whitespace trimmed, case-handled per detector).
	//
	// Detect MUST NOT modify the input text or any fields in the Detector.
	Detect(text string) []Signal
}

// Scanner is the gateway-wide interface for multi-detector content scanning.
// Scanner accepts structured arguments (a map) and runs all enabled detectors
// against the values, returning deduplicated signals.
//
// Scanner implementations are responsible for:
// - Stringifying nested structures (maps, arrays)
// - Running all enabled detectors
// - Deduplicating signals by name
// - Applying confidence thresholds
// - Filtering known test data if configured
//
// Scanner implementations MUST be goroutine-safe.
type Scanner interface {
	// Scan checks all argument values in the map against enabled detectors.
	// Returns deduplicated signals, never nil (empty slice if no signals).
	Scan(args map[string]any) []Signal
}
