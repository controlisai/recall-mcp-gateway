package audit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// hmacSign computes HMAC-SHA256 of the payload using the given secret.
func hmacSign(secret, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}
