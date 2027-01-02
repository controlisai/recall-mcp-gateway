package auth

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// OIDCHandlers handles the SSO login flow endpoints.
type OIDCHandlers struct {
	provider     *OIDCProvider
	userStore    *UserStore
	sessionStore *SessionStore
	claimMapper  *ClaimMapper

	// PKCE state → verifier mapping (short-lived, 10 min TTL)
	mu        sync.Mutex
	pkceState map[string]pkceEntry
}

type pkceEntry struct {
	verifier  string
	expiresAt time.Time
}

// NewOIDCHandlers creates the OIDC auth handlers.
func NewOIDCHandlers(provider *OIDCProvider, userStore *UserStore, sessionStore *SessionStore, claimMapper *ClaimMapper) *OIDCHandlers {
	h := &OIDCHandlers{
		provider:     provider,
		userStore:    userStore,
		sessionStore: sessionStore,
		claimMapper:  claimMapper,
		pkceState:    make(map[string]pkceEntry),
	}
	// Cleanup expired PKCE entries periodically
	go func() {
		for range time.NewTicker(time.Minute).C {
			h.mu.Lock()
			now := time.Now()
			for k, v := range h.pkceState {
				if now.After(v.expiresAt) {
					delete(h.pkceState, k)
				}
			}
			h.mu.Unlock()
		}
	}()
	return h
}

// RegisterRoutes registers the OIDC auth endpoints.
func (h *OIDCHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/sso", h.HandleSSORedirect)
	mux.HandleFunc("GET /auth/callback", h.HandleCallback)
	mux.HandleFunc("POST /auth/logout", h.HandleLogout)
	mux.HandleFunc("POST /auth/login", h.HandleBasicLogin)
}

// HandleSSORedirect initiates the OIDC authorization flow.
func (h *OIDCHandlers) HandleSSORedirect(w http.ResponseWriter, r *http.Request) {
	// Generate PKCE code verifier and state
	verifier, err := GenerateCodeVerifier()
	if err != nil {
		http.Error(w, "failed to generate PKCE verifier", http.StatusInternalServerError)
		return
	}
	stateToken, err := generateToken()
	if err != nil {
		http.Error(w, "failed to generate state", http.StatusInternalServerError)
		return
	}

	// Store verifier keyed by state (10 min TTL)
	h.mu.Lock()
	h.pkceState[stateToken] = pkceEntry{
		verifier:  verifier,
		expiresAt: time.Now().Add(10 * time.Minute),
	}
	h.mu.Unlock()

	// Build auth URL and redirect
	authURL, err := h.provider.AuthURL(stateToken, verifier)
	if err != nil {
		http.Error(w, fmt.Sprintf("OIDC discovery failed: %v", err), http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, authURL, http.StatusFound)
}

// HandleCallback processes the OIDC callback with authorization code.
func (h *OIDCHandlers) HandleCallback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")
	errParam := r.URL.Query().Get("error")

	if errParam != "" {
		errDesc := r.URL.Query().Get("error_description")
		slog.Warn("OIDC callback error", "error", errParam, "description", errDesc)
		http.Error(w, fmt.Sprintf("SSO login failed: %s", errDesc), http.StatusBadRequest)
		return
	}

	if code == "" || state == "" {
		http.Error(w, "missing code or state parameter", http.StatusBadRequest)
		return
	}

	// Retrieve and validate PKCE verifier from state
	h.mu.Lock()
	entry, ok := h.pkceState[state]
	if ok {
		delete(h.pkceState, state)
	}
	h.mu.Unlock()

	if !ok || time.Now().After(entry.expiresAt) {
		http.Error(w, "invalid or expired state parameter", http.StatusBadRequest)
		return
	}

	// Exchange code for tokens
	tokens, err := h.provider.Exchange(code, entry.verifier)
	if err != nil {
		slog.Error("OIDC token exchange failed", "error", err)
		http.Error(w, "token exchange failed", http.StatusInternalServerError)
		return
	}

	if tokens.IDToken == "" {
		http.Error(w, "no id_token in response", http.StatusInternalServerError)
		return
	}

	// Extract claims from id_token
	claims, err := h.provider.ExtractClaims(tokens.IDToken)
	if err != nil {
		slog.Error("OIDC claim extraction failed", "error", err)
		http.Error(w, "failed to extract claims", http.StatusInternalServerError)
		return
	}

	if claims.Subject == "" {
		http.Error(w, "id_token missing sub claim", http.StatusBadRequest)
		return
	}

	// Resolve role from claims
	roleID := h.provider.Config().DefaultRole
	if h.claimMapper != nil {
		roleID = h.claimMapper.ResolveRole(claims.RawClaims)
	}

	// Upsert user
	user, err := h.userStore.UpsertBySSO(
		claims.Subject, claims.Issuer,
		claims.Email, claims.Name, roleID,
	)
	if err != nil {
		slog.Error("OIDC user upsert failed", "error", err, "subject", claims.Subject)
		http.Error(w, "failed to create/update user", http.StatusInternalServerError)
		return
	}

	slog.Info("OIDC login successful", "user", user.Email, "role", user.RoleID, "subject", claims.Subject)

	// Create session
	ip := r.RemoteAddr
	ua := r.UserAgent()
	token, err := h.sessionStore.Create(user.ID, ip, ua)
	if err != nil {
		slog.Error("session creation failed", "error", err)
		http.Error(w, "failed to create session", http.StatusInternalServerError)
		return
	}

	// Set session cookie and redirect to dashboard
	isSecure := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	h.sessionStore.SetCookie(w, token, isSecure)
	http.Redirect(w, r, "/dashboard/", http.StatusFound)
}

// HandleLogout revokes the session and clears the cookie.
func (h *OIDCHandlers) HandleLogout(w http.ResponseWriter, r *http.Request) {
	sess, _ := h.sessionStore.ValidateFromRequest(r)
	if sess != nil {
		_ = h.sessionStore.Revoke(sess.Token)
	}
	h.sessionStore.ClearCookie(w)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "logged out"})
}

// HandleBasicLogin handles username/password login (fallback when no SSO).
// Creates a DB-backed session on success.
func (h *OIDCHandlers) HandleBasicLogin(w http.ResponseWriter, r *http.Request) {
	// This is handled by the dashboard handler's existing basic auth logic,
	// which should be updated to create a DB session instead of in-memory session.
	// For now, return method not allowed — full basic auth integration in dashboard handler.
	http.Error(w, `{"error":"use dashboard login"}`, http.StatusMethodNotAllowed)
}
