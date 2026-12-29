package detect

// ContentDetector wraps a DetectorChain and provides backward-compatible interface
// for existing call sites. It maintains the same API as the previous ContentDetector
// while delegating to the pluggable DetectorChain.
//
// ContentDetector can be configured at runtime via UpdateConfig without restarting
// the gateway.
type ContentDetector struct {
	chain *DetectorChain
}

// NewContentDetector creates a detector with default configuration.
func NewContentDetector() *ContentDetector {
	return &ContentDetector{
		chain: NewDetectorChain(DefaultDetectionConfig()),
	}
}

// Scan checks all argument values against enabled detectors.
// Returns signals for any matches found, deduplicated by signal name.
// This method implements the Scanner interface.
func (d *ContentDetector) Scan(args map[string]any) []Signal {
	return d.chain.Scan(args)
}

// UpdateConfig updates the detector configuration and applies it immediately.
// This can be called at runtime to enable/disable detectors, adjust confidence thresholds,
// or add custom patterns without restarting the gateway.
func (d *ContentDetector) UpdateConfig(cfg DetectionConfig) {
	d.chain.UpdateConfig(cfg)
}

// GetConfig returns a copy of the current configuration.
func (d *ContentDetector) GetConfig() DetectionConfig {
	return d.chain.GetConfig()
}
