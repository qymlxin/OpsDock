package identity

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// OIDCVerifier validates RS256 OIDC ID/Access JWTs against live Discovery + JWKS endpoints (IAM-01).
type OIDCVerifier struct {
	mu          sync.RWMutex
	issuerURL   string
	audience    string
	jwksURI     string
	keys        map[string]*rsa.PublicKey
	fetchedAt   time.Time
	httpClient  *http.Client
}

func NewOIDCVerifier(issuerURL, audience string) *OIDCVerifier {
	return &OIDCVerifier{
		issuerURL:  strings.TrimRight(issuerURL, "/"),
		audience:   audience,
		keys:       make(map[string]*rsa.PublicKey),
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}
}

func (v *OIDCVerifier) refreshKeys(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if time.Since(v.fetchedAt) < 5*time.Minute && len(v.keys) > 0 {
		return nil
	}
	if v.jwksURI == "" {
		discURL := v.issuerURL + "/.well-known/openid-configuration"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, discURL, nil)
		if err != nil {
			return err
		}
		resp, err := v.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("oidc discovery failed: %w", err)
		}
		defer resp.Body.Close()
		var disc struct {
			JWKSURI string `json:"jwks_uri"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&disc); err != nil || disc.JWKSURI == "" {
			return fmt.Errorf("invalid oidc discovery document")
		}
		v.jwksURI = disc.JWKSURI
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURI, nil)
	if err != nil {
		return err
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("fetch jwks failed: %w", err)
	}
	defer resp.Body.Close()
	var jwks struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		return err
	}
	parsed := make(map[string]*rsa.PublicKey, len(jwks.Keys))
	for _, k := range jwks.Keys {
		if k.Kty != "RSA" {
			continue
		}
		nb, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			continue
		}
		eb, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			continue
		}
		eVal := 0
		for _, b := range eb {
			eVal = eVal<<8 + int(b)
		}
		parsed[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: eVal}
	}
	if len(parsed) == 0 {
		return fmt.Errorf("jwks returned no usable RSA keys")
	}
	v.keys = parsed
	v.fetchedAt = time.Now().UTC()
	return nil
}

// VerifyJWT checks RS256 signature, issuer, audience, and expiry, returning a Principal.
func (v *OIDCVerifier) VerifyJWT(ctx context.Context, rawToken string) (kernel.Principal, error) {
	parts := strings.Split(rawToken, ".")
	if len(parts) != 3 {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "malformed JWT")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "invalid JWT header")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil || hdr.Alg != "RS256" {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "unsupported JWT alg; RS256 required")
	}

	if err := v.refreshKeys(ctx); err != nil {
		return kernel.Principal{}, kernel.WrapError(kernel.ErrCodeUnavailable, "OIDC JWKS unavailable", err)
	}
	v.mu.RLock()
	pub, ok := v.keys[hdr.Kid]
	v.mu.RUnlock()
	if !ok {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "unknown JWT kid")
	}

	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "invalid JWT signature encoding")
	}
	signed := []byte(parts[0] + "." + parts[1])
	digest := sha256.Sum256(signed)
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "JWT signature verification failed")
	}

	payBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "invalid JWT payload")
	}
	var claims struct {
		Iss         string   `json:"iss"`
		Sub         string   `json:"sub"`
		Aud         any      `json:"aud"`
		Exp         int64    `json:"exp"`
		Name        string   `json:"name"`
		WorkspaceID string   `json:"workspace_id"`
		Roles       []string `json:"roles"`
		IsAdmin     bool     `json:"is_admin"`
	}
	if err := json.Unmarshal(payBytes, &claims); err != nil {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "invalid JWT claims")
	}
	if claims.Iss != v.issuerURL {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "JWT issuer mismatch")
	}
	if claims.Exp <= time.Now().UTC().Unix() {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "JWT expired")
	}
	if !audMatches(claims.Aud, v.audience) {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "JWT audience mismatch")
	}
	ws := claims.WorkspaceID
	if ws == "" {
		ws = "team"
	}
	name := claims.Name
	if name == "" {
		name = claims.Sub
	}
	return kernel.Principal{
		ID:          claims.Sub,
		WorkspaceID: ws,
		Name:        name,
		Roles:       claims.Roles,
		Source:      "oidc",
		IsAdmin:     claims.IsAdmin,
	}, nil
}

func audMatches(aud any, want string) bool {
	if want == "" {
		return true
	}
	switch v := aud.(type) {
	case string:
		return v == want
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == want {
				return true
			}
		}
	}
	return false
}

// ConfigureOIDC attaches an OIDCVerifier to the identity service from secret refs.
func (s *Service) ConfigureOIDC(ctx context.Context, sec ports.SecretStore) error {
	if s.cfg.Identity.Provider != "oidc" {
		return nil
	}
	if s.cfg.Identity.IssuerRef == "" {
		return nil
	}
	issuer, err := sec.Resolve(ctx, s.cfg.Identity.IssuerRef)
	if err != nil {
		return err
	}
	clientID := ""
	if s.cfg.Identity.ClientIDRef != "" {
		clientID, _ = sec.Resolve(ctx, s.cfg.Identity.ClientIDRef)
	}
	s.mu.Lock()
	s.oidcVerifier = NewOIDCVerifier(issuer, clientID)
	s.mu.Unlock()
	return nil
}

// SetOIDCVerifier directly attaches a verifier (for configured/test server instances).
func (s *Service) SetOIDCVerifier(v *OIDCVerifier) {
	s.mu.Lock()
	s.oidcVerifier = v
	s.mu.Unlock()
}

// ExchangeOIDCToken validates an OIDC JWT and exchanges it for a persisted revocable OpsDock session.
func (s *Service) ExchangeOIDCToken(ctx context.Context, jwtToken string) (string, kernel.Principal, time.Time, error) {
	s.mu.Lock()
	v := s.oidcVerifier
	s.mu.Unlock()
	if v == nil {
		return "", kernel.Principal{}, time.Time{}, kernel.NewError(kernel.ErrCodeUnavailable, "OIDC verifier not configured")
	}
	p, err := v.VerifyJWT(ctx, jwtToken)
	if err != nil {
		return "", kernel.Principal{}, time.Time{}, err
	}
	_ = s.store.EnsureWorkspace(ctx, ports.Workspace{ID: p.WorkspaceID, Name: p.WorkspaceID, CreatedAt: time.Now().UTC()})
	tok, exp, err := s.IssueSession(ctx, p, DefaultSessionTTL)
	return tok, p, exp, err
}
