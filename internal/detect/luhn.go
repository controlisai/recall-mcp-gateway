package detect

import "strings"

// luhnValid checks if a string of digits passes the Luhn algorithm.
// Used to validate credit cards, NPIs, and other checksum-protected numbers.
//
// The Luhn algorithm works as follows:
// 1. From the rightmost digit (excluding check digit), double every second digit
// 2. If doubling results in a number > 9, subtract 9
// 3. Sum all digits
// 4. If the sum is divisible by 10, the number is valid
func luhnValid(s string) bool {
	// Strip all non-digit characters
	digits := ""
	for _, ch := range s {
		if ch >= '0' && ch <= '9' {
			digits += string(ch)
		}
	}

	if len(digits) < 2 {
		return false
	}

	sum := 0
	// Process from right to left
	for i := len(digits) - 1; i >= 0; i-- {
		// Distance from the right (0 = rightmost)
		distance := len(digits) - 1 - i

		digit := int(digits[i] - '0')

		// Double every second digit (starting from position 1 from the right)
		if distance%2 == 1 {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}

		sum += digit
	}

	return sum%10 == 0
}

// luhnValidateFunc returns a ValidateFunc that checks Luhn validity.
// Useful as a ValidateFunc parameter in PatternDef for credit cards and NPIs.
func luhnValidateFunc(match string) bool {
	return luhnValid(match)
}

// luhnValidateWithSkip returns a ValidateFunc that checks Luhn validity
// but skips a list of known test values.
func luhnValidateWithSkip(match string, skip []string) bool {
	// Check against skip list first (case-insensitive)
	normalized := strings.ToLower(match)
	for _, skipVal := range skip {
		if strings.ToLower(skipVal) == normalized {
			return false // This is a test value, skip it
		}
	}
	return luhnValid(match)
}
