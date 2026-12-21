package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const (
	DefaultSessionTTL = 12 * time.Hour
	PairingFileName   = "pairing.token"
)

// Service manages local one-time pairing, OIDC JWT verification, session tokens, and strictly guarded test-identity tokens.
type Service struct {
	mu           sync.Mutex
	cfg          kernel.Config
	store        ports.Store
	iamStore     ports.EnterpriseIAMStore
	pairingCode  string
	pairingUsed  bool
	pairingFile  string
	oidcVerifier *OIDCVerifier
}

func NewService(cfg kernel.Config, store ports.Store) (*Service, error) {
	s := &Service{
		cfg:   cfg,
		store: store,
	}
	if iam, ok := store.(ports.EnterpriseIAMStore); ok {
		s.iamStore = iam
	}
	if cfg.Identity.Provider == "local-pairing" {
		if err := s.initPairingToken(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// SetIAMStore attaches an EnterpriseIAMStore for scoped PAT / service account authentication.
func (s *Service) SetIAMStore(iam ports.EnterpriseIAMStore) {
	s.mu.Lock()
	s.iamStore = iam
	s.mu.Unlock()
}

func (s *Service) initPairingToken() error {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	code := hex.EncodeToString(b)
	s.pairingCode = code
	s.pairingUsed = false
	if s.cfg.Storage.DataDir != "" {
		if err := os.MkdirAll(s.cfg.Storage.DataDir, 0o700); err != nil {
			return err
		}
		p := filepath.Join(s.cfg.Storage.DataDir, PairingFileName)
		if err := os.WriteFile(p, []byte(code+"\n"), 0o600); err != nil {
			return err
		}
		s.pairingFile = p
	}
	return nil
}

// RotatePairingToken creates a fresh one-time pairing token (for CLI/sidecar handshake).
func (s *Service) RotatePairingToken() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.initPairingToken(); err != nil {
		return "", err
	}
	return s.pairingCode, nil
}

// ExchangePairingCode validates the one-time pairing code in constant time and issues a session token.
func (s *Service) ExchangePairingCode(ctx context.Context, code, workspaceID string) (string, kernel.Principal, time.Time, error) {
	if s.cfg.Identity.Provider != "local-pairing" {
		return "", kernel.Principal{}, time.Time{}, kernel.NewError(kernel.ErrCodeForbidden, "local pairing disabled for this identity provider")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pairingUsed || s.pairingCode == "" {
		return "", kernel.Principal{}, time.Time{}, kernel.NewError(kernel.ErrCodeUnauthorized, "pairing code already consumed or unavailable")
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(code)), []byte(s.pairingCode)) != 1 {
		return "", kernel.Principal{}, time.Time{}, kernel.NewError(kernel.ErrCodeUnauthorized, "invalid pairing code")
	}
	s.pairingUsed = true
	if s.pairingFile != "" {
		_ = os.Remove(s.pairingFile)
	}
	if workspaceID == "" {
		workspaceID = "personal"
	}
	_ = s.store.EnsureWorkspace(ctx, ports.Workspace{ID: workspaceID, Name: "Personal Workspace", CreatedAt: time.Now().UTC()})
	p := kernel.Principal{
		ID:          "local-admin",
		WorkspaceID: workspaceID,
		Name:        "本地管理员",
		Roles:       []string{"admin", "operator"},
		Source:      "local-pairing",
		IsAdmin:     true,
	}
	tok, exp, err := s.IssueSession(ctx, p, DefaultSessionTTL)
	return tok, p, exp, err
}

// IssueSession creates a persisted hashed session token (plaintext token is returned once and never stored).
func (s *Service) IssueSession(ctx context.Context, p kernel.Principal, ttl time.Duration) (string, time.Time, error) {
	if ttl <= 0 {
		ttl = DefaultSessionTTL
	}
	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return "", time.Time{}, err
	}
	token := "opd_" + hex.EncodeToString(rawBytes)
	exp := time.Now().UTC().Add(ttl)
	sess := ports.Session{
		TokenHash:   HashToken(token),
		PrincipalID: p.ID,
		WorkspaceID: p.WorkspaceID,
		Roles:       p.Roles,
		IsAdmin:     p.IsAdmin,
		Source:      p.Source,
		ExpiresAt:   exp,
		Revoked:     false,
		CreatedAt:   time.Now().UTC(),
	}
	if err := s.store.CreateSession(ctx, sess); err != nil {
		return "", time.Time{}, err
	}
	return token, exp, nil
}

// Authenticate resolves a bearer/cookie session token or OIDC JWT against persistent storage / JWKS.
func (s *Service) Authenticate(ctx context.Context, token string) (kernel.Principal, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "missing session token")
	}
	// If token is a scoped PAT / Service Account token (opd_pat_...), authenticate via SHA-256 hash.
	if strings.HasPrefix(token, "opd_pat_") {
		s.mu.Lock()
		iam := s.iamStore
		s.mu.Unlock()
		if iam != nil {
			tok, err := iam.GetIAMTokenByHash(ctx, HashToken(token))
			if err != nil {
				return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "invalid personal access token")
			}
			if tok.RevokedAt != nil {
				return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "personal access token revoked")
			}
			if !tok.ExpiresAt.IsZero() && time.Now().UTC().After(tok.ExpiresAt) {
				return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "personal access token expired")
			}
			return kernel.Principal{
				ID:               tok.PrincipalID,
				WorkspaceID:      tok.WorkspaceID,
				Name:             tok.Name,
				Source:           tok.TokenType,
				IsAdmin:          false,
				TokenID:          tok.ID,
				AllowedActions:   tok.AllowedActions,
				AllowedTargetPfx: tok.TargetScope,
			}, nil
		}
	}
	// If token is a 3-part JWT and OIDC is configured, verify RS256 JWT directly.
	if strings.Count(token, ".") == 2 {
		s.mu.Lock()
		v := s.oidcVerifier
		s.mu.Unlock()
		if v != nil {
			return v.VerifyJWT(ctx, token)
		}
	}
	sess, err := s.store.GetSession(ctx, HashToken(token))
	if err != nil {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "invalid or expired session")
	}
	if sess.Revoked {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "session revoked")
	}
	if time.Now().UTC().After(sess.ExpiresAt) {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "session expired")
	}
	if s.cfg.Profile == "server" && sess.Source == "test-identity" {
		return kernel.Principal{}, kernel.NewError(kernel.ErrCodeUnauthorized, "test-identity sessions are forbidden in server profile")
	}
	return kernel.Principal{
		ID:          sess.PrincipalID,
		WorkspaceID: sess.WorkspaceID,
		Name:        sess.PrincipalID,
		Roles:       sess.Roles,
		Source:      sess.Source,
		IsAdmin:     sess.IsAdmin,
	}, nil
}

// IssueTestIdentitySession issues a session for isolated testing ONLY (forbidden in profile=server).
func (s *Service) IssueTestIdentitySession(ctx context.Context, p kernel.Principal) (string, time.Time, error) {
	if s.cfg.Profile == "server" {
		return "", time.Time{}, kernel.NewError(kernel.ErrCodeForbidden, "test-identity is forbidden in profile=server")
	}
	p.Source = "test-identity"
	_ = s.store.EnsureWorkspace(ctx, ports.Workspace{ID: p.WorkspaceID, Name: p.WorkspaceID, CreatedAt: time.Now().UTC()})
	return s.IssueSession(ctx, p, DefaultSessionTTL)
}

func (s *Service) Revoke(ctx context.Context, token string) error {
	return s.store.RevokeSession(ctx, HashToken(token))
}

func (s *Service) RevokePrincipal(ctx context.Context, workspaceID, principalID string) error {
	return s.store.RevokePrincipalSessions(ctx, workspaceID, principalID)
}

func HashToken(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

func PairingFilePath(dataDir string) string {
	return filepath.Join(dataDir, PairingFileName)
}

func ReadPairingTokenFile(dataDir string) (string, error) {
	data, err := os.ReadFile(PairingFilePath(dataDir))
	if err != nil {
		return "", fmt.Errorf("read pairing token: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}
