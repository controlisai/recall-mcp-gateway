package auth

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
)

// Provider adds authentication to outgoing HTTP requests to upstream MCP servers.
// Implementations return headers that the MCP client applies per-request via WithHTTPHeaderFunc.
type Provider interface {
	// Headers returns the auth headers to apply to an outgoing request.
	Headers(ctx context.Context) map[string]string

	// Name returns the auth type for logging (e.g., "bearer", "basic", "none").
	Name() string
}

// TransportProvider is implemented by auth providers that need a custom http.Client
// (e.g., mTLS) instead of just adding headers. The upstream client checks for this
// interface and uses WithHTTPBasicClient instead of WithHTTPHeaderFunc.
type TransportProvider interface {
	Provider
	HTTPClient() *http.Client
}

// RefreshableProvider can invalidate and re-acquire credentials (e.g., OAuth token refresh).
type RefreshableProvider interface {
	Provider
	InvalidateToken()
}

// ReloadableProvider can reload credentials from disk (e.g., mTLS cert rotation).
type ReloadableProvider interface {
	Provider
	Reload() error
}

// Config defines per-server auth configuration.
type Config struct {
	Type         string            `yaml:"type" json:"type"`                                     // "none", "bearer", "basic", "headers", "oauth_client_credentials", "mtls"
	Token        string            `yaml:"token,omitempty" json:"token,omitempty"`                // bearer token (supports ${ENV_VAR})
	Username     string            `yaml:"username,omitempty" json:"username,omitempty"`          // basic auth username
	Password     string            `yaml:"password,omitempty" json:"password,omitempty"`          // basic auth password (supports ${ENV_VAR})
	Headers      map[string]string `yaml:"headers,omitempty" json:"headers,omitempty"`            // custom headers (values support ${ENV_VAR})
	TokenURL     string            `yaml:"token_url,omitempty" json:"tokenUrl,omitempty"`         // OAuth token endpoint
	ClientID     string            `yaml:"client_id,omitempty" json:"clientId,omitempty"`         // OAuth client ID
	ClientSecret string            `yaml:"client_secret,omitempty" json:"clientSecret,omitempty"` // OAuth client secret (supports ${ENV_VAR})
	Scopes       []string          `yaml:"scopes,omitempty" json:"scopes,omitempty"`              // OAuth scopes
	ClientCert   string            `yaml:"client_cert,omitempty" json:"clientCert,omitempty"`     // mTLS client certificate path
	ClientKey    string            `yaml:"client_key,omitempty" json:"clientKey,omitempty"`       // mTLS client private key path
	CACert             string            `yaml:"ca_cert,omitempty" json:"caCert,omitempty"`             // CA cert for server verification (file path, inline PEM, or ${ENV_VAR})
	Issuer             string            `yaml:"issuer,omitempty" json:"issuer,omitempty"`              // expected JWT issuer for iss validation (oauth_client_credentials)
	AdditionalHeaders  map[string]string // extra secret headers sent alongside any auth type
	InsecureSkipVerify bool              // disable upstream TLS certificate verification
}

// NewProvider creates an auth provider from config.
// If cfg is nil or type is empty/"none", returns NoneProvider.
// After constructing the base provider, wraps with custom TLS transport if
// InsecureSkipVerify or CACert is set (applies to ALL auth types).
func NewProvider(cfg *Config) (Provider, error) {
	if cfg == nil {
		return &NoneProvider{}, nil
	}

	var p Provider
	var err error

	switch cfg.Type {
	case "", "none":
		p = &NoneProvider{}

	case "bearer":
		token := ExpandEnv(cfg.Token)
		if token == "" {
			return nil, fmt.Errorf("auth: bearer requires token")
		}
		p = &BearerProvider{token: token}

	case "basic":
		username := ExpandEnv(cfg.Username)
		password := ExpandEnv(cfg.Password)
		if username == "" {
			return nil, fmt.Errorf("auth: basic requires username")
		}
		p = NewBasicProvider(username, password)

	case "headers":
		headers := make(map[string]string, len(cfg.Headers))
		for k, v := range cfg.Headers {
			headers[k] = ExpandEnv(v)
		}
		p = &HeadersProvider{headers: headers}

	case "oauth_client_credentials":
		tokenURL := ExpandEnv(cfg.TokenURL)
		clientID := ExpandEnv(cfg.ClientID)
		clientSecret := ExpandEnv(cfg.ClientSecret)
		if tokenURL == "" {
			return nil, fmt.Errorf("auth: oauth_client_credentials requires token_url")
		}
		if clientID == "" {
			return nil, fmt.Errorf("auth: oauth_client_credentials requires client_id")
		}
		if clientSecret == "" {
			return nil, fmt.Errorf("auth: oauth_client_credentials requires client_secret")
		}
		p = NewOAuthClientCredentialsProvider(OAuthClientCredentialsConfig{
			TokenURL:       tokenURL,
			ClientID:       clientID,
			ClientSecret:   clientSecret,
			Scopes:         cfg.Scopes,
			ExpectedIssuer: ExpandEnv(cfg.Issuer),
		})

	case "mtls":
		certPath := ExpandEnv(cfg.ClientCert)
		keyPath := ExpandEnv(cfg.ClientKey)
		if certPath == "" {
			return nil, fmt.Errorf("auth: mtls requires client_cert")
		}
		if keyPath == "" {
			return nil, fmt.Errorf("auth: mtls requires client_key")
		}
		caPath := ExpandEnv(cfg.CACert)
		p, err = NewMTLSProvider(MTLSConfig{
			ClientCert:         certPath,
			ClientKey:          keyPath,
			CACert:             caPath,
			InsecureSkipVerify: cfg.InsecureSkipVerify,
		})
		if err != nil {
			return nil, err
		}

	default:
		return nil, fmt.Errorf("auth: unsupported type %q", cfg.Type)
	}

	// Wrap with additional secret headers if configured (Layer 2).
	// Goes before TLS wrap so the wrapper chain is: TLS → headerMerge → base provider.
	if len(cfg.AdditionalHeaders) > 0 {
		expanded := make(map[string]string, len(cfg.AdditionalHeaders))
		for k, v := range cfg.AdditionalHeaders {
			expanded[k] = ExpandEnv(v)
		}
		p = &headerMergeWrapper{Provider: p, extra: expanded}
	}

	// Wrap non-TransportProvider with custom TLS if skip-verify or CA cert is configured.
	// mTLS already handles these via its own tls.Config, so skip wrapping for TransportProviders.
	if _, isTP := p.(TransportProvider); !isTP {
		caCert := ExpandEnv(cfg.CACert)
		if cfg.InsecureSkipVerify || caCert != "" {
			wrapped, wrapErr := wrapTLSTransport(p, cfg.InsecureSkipVerify, caCert)
			if wrapErr != nil {
				return nil, wrapErr
			}
			p = wrapped
		}
	}

	return p, nil
}

// wrapTLSTransport wraps a header-based provider with a custom TLS http.Client.
// Handles InsecureSkipVerify, custom CA certificates, or both.
// CACert can be a file path, inline PEM content (starts with "-----BEGIN"), or empty.
func wrapTLSTransport(p Provider, insecureSkipVerify bool, caCert string) (Provider, error) {
	tlsCfg := &tls.Config{
		InsecureSkipVerify: insecureSkipVerify, //nolint:gosec // configurable for dev/staging
	}

	if insecureSkipVerify {
		slog.Warn("TLS verification disabled for upstream server", "component", "auth")
		if caCert != "" {
			slog.Warn("CA certificate ignored — InsecureSkipVerify takes precedence", "component", "auth")
		}
	}

	// Load custom CA cert (file path or inline PEM)
	if caCert != "" && !insecureSkipVerify {
		pool, err := loadCACert(caCert)
		if err != nil {
			return nil, fmt.Errorf("auth: load CA cert: %w", err)
		}
		tlsCfg.RootCAs = pool
		slog.Info("custom CA certificate configured for upstream server", "component", "auth")
	}

	return &tlsTransportWrapper{
		Provider: p,
		client: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: tlsCfg,
			},
		},
	}, nil
}

// loadCACert loads a CA certificate from inline PEM content or a file path.
func loadCACert(caCert string) (*x509.CertPool, error) {
	var pemData []byte
	var source string
	if strings.HasPrefix(strings.TrimSpace(caCert), "-----BEGIN") {
		// Inline PEM content
		pemData = []byte(caCert)
		source = "inline PEM"
	} else {
		// File path
		source = caCert
		var err error
		pemData, err = os.ReadFile(caCert)
		if err != nil {
			return nil, fmt.Errorf("read CA cert %s: %w", caCert, err)
		}
	}

	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemData) {
		return nil, fmt.Errorf("failed to parse CA certificate PEM (%s)", source)
	}
	return pool, nil
}

// tlsTransportWrapper wraps a header-based auth provider to also provide
// an http.Client with custom TLS configuration (skip-verify and/or custom CA).
type tlsTransportWrapper struct {
	Provider
	client *http.Client
}

func (w *tlsTransportWrapper) HTTPClient() *http.Client { return w.client }

// headerMergeWrapper merges additional secret headers into the base provider's headers.
// Layer 2 (extra secrets) is applied first, then Layer 3 (auth-specific) wins on conflict.
type headerMergeWrapper struct {
	Provider
	extra map[string]string // env-expanded at construction time
}

func (w *headerMergeWrapper) Headers(ctx context.Context) map[string]string {
	m := make(map[string]string, len(w.extra))
	for k, v := range w.extra {
		m[k] = v // Layer 2: additional secret headers
	}
	for k, v := range w.Provider.Headers(ctx) {
		m[k] = v // Layer 3: auth-specific headers win on conflict
	}
	return m
}

// ExpandEnv replaces ${VAR} patterns in s with environment variable values.
// Only ${VAR} syntax is supported (not $VAR). Unknown variables resolve to empty string.
func ExpandEnv(s string) string {
	if !strings.Contains(s, "${") {
		return s
	}
	return os.Expand(s, func(key string) string {
		return os.Getenv(key)
	})
}

// Compile-time interface checks.
var (
	_ Provider = (*NoneProvider)(nil)
	_ Provider = (*BearerProvider)(nil)
	_ Provider = (*BasicProvider)(nil)
	_ Provider = (*HeadersProvider)(nil)
	_ Provider          = (*OAuthClientCredentialsProvider)(nil)
	_ Provider            = (*MTLSProvider)(nil)
	_ TransportProvider   = (*MTLSProvider)(nil)
	_ TransportProvider   = (*tlsTransportWrapper)(nil)
	_ ReloadableProvider  = (*MTLSProvider)(nil)
	_ RefreshableProvider = (*OAuthClientCredentialsProvider)(nil)
)

// NoneProvider adds no authentication headers.
type NoneProvider struct{}

func (p *NoneProvider) Headers(ctx context.Context) map[string]string { return nil }
func (p *NoneProvider) Name() string                                  { return "none" }
