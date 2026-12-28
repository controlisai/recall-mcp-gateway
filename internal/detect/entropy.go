package detect

import (
	"math"
)

// shannonEntropy calculates the Shannon entropy of a string.
// Higher entropy indicates more randomness/unpredictability.
// Measured in bits per character.
//
// Real authentication tokens typically have entropy > 3.5 bits/char (high randomness).
// Documentation examples and test data typically have entropy < 3.0 bits/char.
//
// Formula: H = -sum(p_i * log2(p_i)) for each unique character, where p_i is frequency.
func shannonEntropy(s string) float64 {
	if len(s) == 0 {
		return 0.0
	}

	// Count frequency of each byte
	freq := make(map[byte]int)
	for i := 0; i < len(s); i++ {
		freq[s[i]]++
	}

	// Calculate entropy
	var entropy float64
	length := float64(len(s))

	for _, count := range freq {
		p := float64(count) / length
		entropy -= p * math.Log2(p)
	}

	return entropy
}

// isHighEntropy checks if a string's Shannon entropy exceeds a threshold.
// Useful for distinguishing real tokens from examples.
//
// Recommended thresholds:
//   - 3.5+ bits/char: likely a real token (high randomness)
//   - 2.5-3.5 bits/char: unclear (may be test data or compressed)
//   - <2.5 bits/char: likely not a token (low randomness, documentation examples)
func isHighEntropy(s string, threshold float64) bool {
	return shannonEntropy(s) >= threshold
}
