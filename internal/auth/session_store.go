package auth

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"
)

// Session represents an authenticated dashboard session.
type Session struct {
	Token        string    `json:"token"`
	UserID       string    `json:"user_id"`
	ExpiresAt    time.Time `json:"expires_at"`
	CreatedAt    time.Time `json:"created_at"`
	LastActivity time.Time `json:"last_activity"`
	IPAddress    string    `json:"ip_address,omitempty"`
	UserAgent    string    `json:"user_agent,omitempty"`
}

// SessionStore manages persistent sessions backed by the gateway database.
type SessionStore struct {
	db     *sql.DB
	ttl    time.Duration
	stopCh chan struct{}
}

// NewSessionStore creates a session store with the given TTL.
func NewSessionStore(db *sql.DB, ttl time.Duration) *SessionStore {
	if ttl <= 0 {
		ttl = 8 * time.Hour
	}
	s := &SessionStore{db: db, ttl: ttl, stopCh: make(chan struct{})}
	go s.cleanup()
	return s
}

// CreateSchema creates the sessions table if it doesn't exist.
func (s *SessionStore) CreateSchema() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS sessions (
			token         TEXT PRIMARY KEY,
			user_id       TEXT NOT NULL,
			expires_at    TEXT NOT NULL,
			created_at    TEXT NOT NULL,
			last_activity TEXT NOT NULL,
			ip_address    TEXT DEFAULT '',
			user_agent    TEXT DEFAULT ''
		);
		CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);
		CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);
	`)
	return err
}

// Create generates a new session token and persists the session.
func (s *SessionStore) Create(userID, ip, ua string) (string, error) {
	token, err := generateToken()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	expiresAt := now.Add(s.ttl)

	_, err = s.db.Exec(`
		INSERT INTO sessions (token, user_id, expires_at, created_at, last_activity, ip_address, user_agent)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		token, userID, formatTime(expiresAt), formatTime(now), formatTime(now), ip, ua,
	)
	if err != nil {
		return "", err
	}
	return token, nil
}

// Validate checks if a session token is valid and returns the associated user ID.
// Returns nil if the session is expired or not found.
func (s *SessionStore) Validate(token string) (*Session, error) {
	if token == "" {
		return nil, nil
	}

	var sess Session
	var expiresAt, createdAt, lastActivity string
	err := s.db.QueryRow(`
		SELECT token, user_id, expires_at, created_at, last_activity, ip_address, user_agent
		FROM sessions WHERE token = ?`, token,
	).Scan(&sess.Token, &sess.UserID, &expiresAt, &createdAt, &lastActivity, &sess.IPAddress, &sess.UserAgent)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	sess.ExpiresAt = parseTime(expiresAt)
	sess.CreatedAt = parseTime(createdAt)
	sess.LastActivity = parseTime(lastActivity)

	if time.Now().UTC().After(sess.ExpiresAt) {
		return nil, nil // expired
	}
	return &sess, nil
}

// Touch updates the last_activity timestamp for a session.
func (s *SessionStore) Touch(token string) {
	now := formatTime(time.Now().UTC())
	_, _ = s.db.Exec("UPDATE sessions SET last_activity = ? WHERE token = ?", now, token)
}

// Revoke deletes a specific session.
func (s *SessionStore) Revoke(token string) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE token = ?", token)
	return err
}

// RevokeAllForUser deletes all sessions for a user (logout everywhere).
func (s *SessionStore) RevokeAllForUser(userID string) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE user_id = ?", userID)
	return err
}

// ValidateFromRequest extracts and validates the session from a cookie or header.
func (s *SessionStore) ValidateFromRequest(r *http.Request) (*Session, error) {
	// Try cookie first
	if cookie, err := r.Cookie("recall_session"); err == nil && cookie.Value != "" {
		return s.Validate(cookie.Value)
	}
	return nil, nil
}

// SetCookie sets the session cookie on the response.
func (s *SessionStore) SetCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     "recall_session",
		Value:    token,
		Path:     "/",
		MaxAge:   int(s.ttl.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}

// ClearCookie removes the session cookie.
func (s *SessionStore) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "recall_session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
	})
}

// Stop halts the background cleanup goroutine.
func (s *SessionStore) Stop() {
	close(s.stopCh)
}

// cleanup removes expired sessions every 5 minutes.
func (s *SessionStore) cleanup() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			now := formatTime(time.Now().UTC())
			result, err := s.db.Exec("DELETE FROM sessions WHERE expires_at < ?", now)
			if err != nil {
				slog.Error("session cleanup failed", "error", err)
				continue
			}
			if n, _ := result.RowsAffected(); n > 0 {
				slog.Debug("expired sessions cleaned up", "count", n)
			}
		case <-s.stopCh:
			return
		}
	}
}

// generateToken creates a cryptographically random 64-character hex token.
func generateToken() (string, error) {
	b := make([]byte, 32) // 256 bits
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
