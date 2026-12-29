package detect

import (
	"fmt"
	"sync"
)

// DetectionConfig controls which detectors are enabled and how they behave.
// All fields are optional; unset fields use sensible defaults.
//
// DetectionConfig is passed to DetectorChain via UpdateConfig and is
// persisted to the database, so changes survive gateway restarts.
type DetectionConfig struct {
	// EnabledCategories maps category name to whether it should be scanned.
	// Keys: "pii", "phi", "credential", "destructive", "sensitive_path"
	// If a category is not present in the map, it defaults to enabled (true).
	EnabledCategories map[string]bool `json:"enabled_categories"`

	// ConfidenceThreshold is the minimum confidence (0.0-1.0) for a signal to be reported.
	// Signals with confidence < threshold are suppressed.
	// Default: 0.7 (suppresses low-confidence email/phone unless admin lowers it)
	ConfidenceThreshold float64 `json:"confidence_threshold"`

	// SkipTestData controls whether known test/demo values are filtered out.
	// If true, values in KnownTestValues are never reported as signals.
	// Default: true (safe, avoids noise from documentation examples)
	SkipTestData bool `json:"skip_test_data"`

	// CustomPatterns are user-added patterns that extend the built-in set.
	// Persisted in the database under the "detection_custom_patterns" key.
	CustomPatterns []PatternDef `json:"custom_patterns,omitempty"`
}

// DefaultDetectionConfig returns a safe default configuration.
// All categories enabled, confidence threshold 0.7, test data skipped.
func DefaultDetectionConfig() DetectionConfig {
	return DetectionConfig{
		EnabledCategories: map[string]bool{
			"pii":            true,
			"phi":            true,
			"credential":     true,
			"destructive":    true,
			"sensitive_path": true,
		},
		ConfidenceThreshold: 0.7,
		SkipTestData:        true,
	}
}

// DetectorChain composes multiple Detector implementations and applies
// filtering and deduplication to their outputs.
//
// DetectorChain is the primary Scanner implementation used throughout the gateway.
// It runs all enabled detectors, applies confidence thresholds, skips test data,
// and deduplicates signals by name before returning.
//
// DetectorChain is goroutine-safe: Scan() and GetConfig() are read-only,
// UpdateConfig() is protected by a mutex.
type DetectorChain struct {
	mu        sync.RWMutex
	config    DetectionConfig
	detectors []Detector // Built-in + custom detectors
}

// NewDetectorChain creates a DetectorChain with the given configuration.
// Builds the detector set from built-in patterns and custom patterns in config.
func NewDetectorChain(cfg DetectionConfig) *DetectorChain {
	dc := &DetectorChain{
		config: cfg,
	}
	dc.rebuildDetectors()
	return dc
}

// rebuildDetectors rebuilds the detector list from config.
// Called on initialization and after UpdateConfig.
func (c *DetectorChain) rebuildDetectors() {
	var detectors []Detector

	// Add built-in detectors
	for _, def := range PIIPatterns {
		detectors = append(detectors, NewPatternDetector(def))
	}
	for _, def := range PHIPatterns {
		detectors = append(detectors, NewPatternDetector(def))
	}
	for _, def := range CredentialPatterns {
		detectors = append(detectors, NewPatternDetector(def))
	}
	for _, def := range SensitivePatterns {
		detectors = append(detectors, NewPatternDetector(def))
	}

	// Add custom detectors
	for _, def := range c.config.CustomPatterns {
		detectors = append(detectors, NewPatternDetector(def))
	}

	c.detectors = detectors
}

// UpdateConfig updates the configuration and rebuilds the detector set.
// This applies immediately to all subsequent Scan() calls.
//
// UpdateConfig is goroutine-safe and can be called concurrently.
func (c *DetectorChain) UpdateConfig(cfg DetectionConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Validate category names
	for category := range cfg.EnabledCategories {
		if !isValidCategory(category) {
			// Silently skip invalid categories
			delete(cfg.EnabledCategories, category)
		}
	}

	c.config = cfg
	c.rebuildDetectors()
}

// GetConfig returns a copy of the current configuration.
func (c *DetectorChain) GetConfig() DetectionConfig {
	c.mu.RLock()
	defer c.mu.RUnlock()

	cfg := c.config
	// Deep copy EnabledCategories map
	cfg.EnabledCategories = make(map[string]bool)
	for k, v := range c.config.EnabledCategories {
		cfg.EnabledCategories[k] = v
	}
	return cfg
}

// Scan implements the Scanner interface.
// Scans all argument values in the map, runs all enabled detectors,
// applies filtering (confidence threshold, test data), deduplicates by signal name.
//
// Scan is goroutine-safe and read-only on the config.
func (c *DetectorChain) Scan(args map[string]any) []Signal {
	if len(args) == 0 {
		return nil
	}

	c.mu.RLock()
	detectors := c.detectors
	cfg := c.config
	c.mu.RUnlock()

	// Collect all signals across all values
	seen := make(map[string]bool)
	var signals []Signal

	for key, val := range args {
		str := stringify(val)
		if str == "" {
			continue
		}

		for _, detector := range detectors {
			// Skip if this category is disabled
			category := detector.Category()
			if enabled, exists := cfg.EnabledCategories[category]; exists && !enabled {
				continue
			}

			// Run the detector
			matches := detector.Detect(str)
			if len(matches) == 0 {
				continue
			}

			for _, signal := range matches {
				// Skip if we've already reported this signal type
				if seen[signal.Name] {
					continue
				}

				// Skip if test data filtering is enabled and this matches known test data
				if cfg.SkipTestData && isKnownTestValue(signal.Detail) {
					continue
				}

				// Skip if confidence is below threshold
				if signal.Confidence > 0 && signal.Confidence < cfg.ConfidenceThreshold {
					continue
				}

				seen[signal.Name] = true
				// Set the argument key in the message for context
				signal.Message = signal.Name + " detected in argument \"" + key + "\""
				signals = append(signals, signal)
			}
		}
	}

	return signals
}

// isValidCategory checks if a category name is in the allowed list.
func isValidCategory(cat string) bool {
	validCategories := map[string]bool{
		"pii":            true,
		"phi":            true,
		"credential":     true,
		"destructive":    true,
		"sensitive_path": true,
	}
	return validCategories[cat]
}

// stringify converts any value to a string for scanning.
// Recursively handles maps and arrays.
func stringify(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case fmt.Stringer:
		return val.String()
	case map[string]any:
		var result string
		for _, mv := range val {
			result += stringify(mv) + " "
		}
		return result
	case []any:
		var result string
		for _, item := range val {
			result += stringify(item) + " "
		}
		return result
	default:
		return fmt.Sprintf("%v", v)
	}
}
