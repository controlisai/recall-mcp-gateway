package auth

import (
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

func init() {
	cryptoRandReader = crand.Reader
}

// OIDCConfig holds the configuration for OIDC authentication.
type OIDCConfig struct {
	Enabled      bool   `yaml:"enabled" json:"enabled"`
	Issuer       string `yaml:"issuer" json:"issuer"`
	ClientID     string `yaml:"client_id" json:"client_id"`
	ClientSecret string `yaml:"client_secret" json:"-"`
	RedirectURI  string `yaml:"redirect_uri" json:"redirect_uri"`
	Scopes       []string `yaml:"scopes" json:"scopes"`
	SessionTTL   string `yaml:"session_ttl" json:"session_ttl"`
	AutoCreateUsers bool `yaml:"auto_create_users" json:"auto_create_users"`
	DefaultRole  string `yaml:"default_role" json:"default_role"`
}

// OIDCClaims holds the extracted claims from an OIDC id_token.
type OIDCClaims struct {
	Subject   string                 `json:"sub"`
	Email     string                 `json:"email"`
	Name      string                 `json:"name"`
	Groups    []string               `json:"groups,omitempty"`
	RawClaims map[string]interface{} `json:"raw_claims,omitempty"`
	Issuer    string                 `json:"iss"`
}

// OIDCTokens holds the token response from the OIDC provider.
type OIDCTokens struct {
	AccessToken  string `json:"access_token"`
	IDToken      string `json:"id_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

// OIDCProvider handles OIDC authentication flows.
type OIDCProvider struct {
	config      OIDCConfig
	httpClient  *http.Client

	// Discovered endpoints (fetched from .well-known/openid-configuration)
	mu          sync.RWMutex
	authURL     string
	tokenURL    string
	jwksURL     string
	userInfoURL string
	discovered  bool
}

// NewOIDCProvider creates an OIDC provider and discovers endpoints.
func NewOIDCProvider(cfg OIDCConfig) (*OIDCProvider, error) {
	if cfg.Issuer == "" {
		return nil, fmt.Errorf("OIDC issuer is required")
	}
	if cfg.ClientID == "" {
		return nil, fmt.Errorf("OIDC client_id is required")
	}
	if len(cfg.Scopes) == 0 {
		cfg.Scopes = []string{"openid", "email", "profile"}
	}
	if cfg.DefaultRole == "" {
		cfg.DefaultRole = "viewer"
	}

	p := &OIDCProvider{
		config:     cfg,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}

	if err := p.discover(); err != nil {
		slog.Warn("OIDC discovery failed on startup, will retry on first request", "error", err)
	}

	return p, nil
}

// discover fetches the OIDC discovery document.
func (p *OIDCProvider) discover() error {
	discoveryURL := strings.TrimSuffix(p.config.Issuer, "/") + "/.well-known/openid-configuration"
	resp, err := p.httpClient.Get(discoveryURL)
	if err != nil {
		return fmt.Errorf("fetch discovery: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("discovery returned %d", resp.StatusCode)
	}

	var doc struct {
		AuthEndpoint     string `json:"authorization_endpoint"`
		TokenEndpoint    string `json:"token_endpoint"`
		JWKSURI          string `json:"jwks_uri"`
		UserInfoEndpoint string `json:"userinfo_endpoint"`
		Issuer           string `json:"issuer"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return fmt.Errorf("decode discovery: %w", err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.authURL = doc.AuthEndpoint
	p.tokenURL = doc.TokenEndpoint
	p.jwksURL = doc.JWKSURI
	p.userInfoURL = doc.UserInfoEndpoint
	p.discovered = true

	slog.Info("OIDC discovery complete",
		"issuer", doc.Issuer,
		"auth_url", doc.AuthEndpoint,
		"token_url", doc.TokenEndpoint)
	return nil
}

// ensureDiscovered retries discovery if it failed on startup.
func (p *OIDCProvider) ensureDiscovered() error {
	p.mu.RLock()
	if p.discovered {
		p.mu.RUnlock()
		return nil
	}
	p.mu.RUnlock()
	return p.discover()
}

// AuthURL builds the authorization redirect URL with PKCE.
func (p *OIDCProvider) AuthURL(state, codeVerifier string) (string, error) {
	if err := p.ensureDiscovered(); err != nil {
		return "", err
	}

	p.mu.RLock()
	authURL := p.authURL
	p.mu.RUnlock()

	// Generate PKCE code challenge
	challenge := generateCodeChallenge(codeVerifier)

	params := url.Values{
		"response_type":         {"code"},
		"client_id":             {p.config.ClientID},
		"redirect_uri":          {p.config.RedirectURI},
		"scope":                 {strings.Join(p.config.Scopes, " ")},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}

	return authURL + "?" + params.Encode(), nil
}

// Exchange trades an authorization code for tokens.
func (p *OIDCProvider) Exchange(code, codeVerifier string) (*OIDCTokens, error) {
	if err := p.ensureDiscovered(); err != nil {
		return nil, err
	}

	p.mu.RLock()
	tokenURL := p.tokenURL
	p.mu.RUnlock()

	data := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {p.config.RedirectURI},
		"client_id":     {p.config.ClientID},
		"client_secret": {p.config.ClientSecret},
		"code_verifier": {codeVerifier},
	}

	resp, err := p.httpClient.PostForm(tokenURL, data)
	if err != nil {
		return nil, fmt.Errorf("token exchange: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token exchange failed: %d %s", resp.StatusCode, string(body))
	}

	var tokens OIDCTokens
	if err := json.Unmarshal(body, &tokens); err != nil {
		return nil, fmt.Errorf("decode tokens: %w", err)
	}
	return &tokens, nil
}

// ExtractClaims parses claims from an id_token JWT (payload only, no signature verification here).
// Signature verification should be done via JWKS — for Phase 1, we trust the token endpoint response.
func (p *OIDCProvider) ExtractClaims(idToken string) (*OIDCClaims, error) {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid JWT format")
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("decode JWT payload: %w", err)
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, fmt.Errorf("parse JWT payload: %w", err)
	}

	claims := &OIDCClaims{
		RawClaims: raw,
	}

	if sub, ok := raw["sub"].(string); ok {
		claims.Subject = sub
	}
	if email, ok := raw["email"].(string); ok {
		claims.Email = email
	}
	if name, ok := raw["name"].(string); ok {
		claims.Name = name
	} else if name, ok := raw["preferred_username"].(string); ok {
		claims.Name = name
	}
	if iss, ok := raw["iss"].(string); ok {
		claims.Issuer = iss
	}

	// Extract groups (may be string array or interface array)
	if groups, ok := raw["groups"]; ok {
		switch g := groups.(type) {
		case []interface{}:
			for _, v := range g {
				if s, ok := v.(string); ok {
					claims.Groups = append(claims.Groups, s)
				}
			}
		case []string:
			claims.Groups = g
		}
	}

	return claims, nil
}

// Config returns the OIDC configuration (for handlers).
func (p *OIDCProvider) Config() OIDCConfig {
	return p.config
}

// generateCodeChallenge creates an S256 PKCE code challenge from a verifier.
func generateCodeChallenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// GenerateCodeVerifier creates a cryptographically random PKCE code verifier.
func GenerateCodeVerifier() (string, error) {
	b := make([]byte, 32)
	if _, err := io.ReadFull(cryptoRandReader, b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// cryptoRandReader is the crypto/rand reader.
var cryptoRandReader io.Reader
