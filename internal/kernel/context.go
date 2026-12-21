package kernel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
)

type ctxKey string

const (
	ctxRequestID   ctxKey = "opsdock.request_id"
	ctxPrincipal   ctxKey = "opsdock.principal"
	ctxWorkspaceID ctxKey = "opsdock.workspace_id"
	ctxInstanceID  ctxKey = "opsdock.instance_id"
)

// Principal represents the authenticated actor in a request or job context.
type Principal struct {
	ID               string   `json:"id"`
	WorkspaceID      string   `json:"workspaceId"`
	Name             string   `json:"name"`
	Roles            []string `json:"roles"`
	Source           string   `json:"source"` // local-pairing, oidc, pat, service_account, test-identity, system-worker
	IsAdmin          bool     `json:"isAdmin"`
	TokenID          string   `json:"tokenId,omitempty"`
	AllowedActions   []string `json:"allowedActions,omitempty"`
	AllowedTargetPfx string   `json:"allowedTargetPfx,omitempty"`
}

func NewRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "req-" + hex.EncodeToString(b)
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxRequestID, id)
}

func RequestIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxRequestID).(string); ok && v != "" {
		return v
	}
	return ""
}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	ctx = context.WithValue(ctx, ctxPrincipal, p)
	if p.WorkspaceID != "" {
		ctx = context.WithValue(ctx, ctxWorkspaceID, p.WorkspaceID)
	}
	return ctx
}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxPrincipal).(Principal)
	return p, ok
}

func WithWorkspaceID(ctx context.Context, wsID string) context.Context {
	return context.WithValue(ctx, ctxWorkspaceID, wsID)
}

func WorkspaceIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxWorkspaceID).(string); ok {
		return v
	}
	return ""
}

func WithInstanceID(ctx context.Context, instID string) context.Context {
	return context.WithValue(ctx, ctxInstanceID, instID)
}

func InstanceIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxInstanceID).(string); ok {
		return v
	}
	return ""
}

// AuthzRequest is passed to the mandatory kernel authorization hook.
type AuthzRequest struct {
	Principal   Principal
	WorkspaceID string
	ProjectID   string
	TargetID    string
	Action      string
	Resource    string
	ResourceID  string
	ApprovalID  string
	TaskID      string
	Attributes  map[string]string
}

// AuthzDecision is returned by the authorization hook.
type AuthzDecision struct {
	Allowed bool
	Reason  string
}

// Authorizer is the mandatory platform authorization boundary checked by kernel and modules.
type Authorizer interface {
	Authorize(ctx context.Context, req AuthzRequest) (AuthzDecision, error)
}

// AuthzCacheInvalidator is optionally implemented by Authorizer engines with per-workspace caching.
type AuthzCacheInvalidator interface {
	InvalidateWorkspace(workspaceID string)
}

// EnforceAuthz is the non-bypassable execution check helper. Default-deny when authorizer is nil.
func EnforceAuthz(ctx context.Context, authz Authorizer, req AuthzRequest) error {
	if authz == nil {
		return NewError(ErrCodeForbidden, "authorization engine not configured (default deny)")
	}
	if req.Principal.ID == "" {
		return NewError(ErrCodeUnauthorized, "authentication required")
	}
	dec, err := authz.Authorize(ctx, req)
	if err != nil {
		return WrapError(ErrCodeForbidden, "authorization check failed", err)
	}
	if !dec.Allowed {
		reason := dec.Reason
		if reason == "" {
			reason = "permission denied"
		}
		return NewError(ErrCodeForbidden, reason)
	}
	return nil
}
