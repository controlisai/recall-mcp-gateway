package admin

import (
	"crypto/subtle"
	"net/http"
)

// RecallKeyHeader is the custom header for gateway authentication.
const RecallKeyHeader = "X-Recall-Key"

// AdminAuthChecker provides shared admin endpoint authentication.
// When AdminKey is empty, all requests are allowed (dev/standalone mode).
// When AdminKey is set, requests must provide either:
//   - X-Recall-Key: <admin_key>
//   - A valid dashboard session cookie (via SessionValidator)
type AdminAuthChecker struct {
	AdminKey         string
	SessionValidator func(r *http.Request) bool
}

// CheckAuth verifies the request is authorized. Returns true if allowed.
// Writes 401/403 response and returns false if denied.
func (c *AdminAuthChecker) CheckAuth(w http.ResponseWriter, r *http.Request) bool {
	if c.AdminKey == "" {
		return true // no auth configured — open access (dev mode)
	}
	// Accept dashboard session cookie
	if c.SessionValidator != nil && c.SessionValidator(r) {
		return true
	}
	// Accept admin_key via X-Recall-Key header
	recallKey := r.Header.Get(RecallKeyHeader)
	if recallKey == "" {
		http.Error(w, `{"error":"unauthorized","hint":"provide admin key via X-Recall-Key header"}`, http.StatusUnauthorized)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(recallKey), []byte(c.AdminKey)) != 1 {
		http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
		return false
	}
	return true
}
