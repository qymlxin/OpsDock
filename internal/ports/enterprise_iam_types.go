package ports

import (
	"context"
	"time"
)

// --- v1.1.0 Enterprise IAM, Hierarchical Groups, ABAC, Scoped PATs, SQL Field Masking & Workspace Editions ---

type IAMUser struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspaceId"`
	Username       string    `json:"username"`
	Email          string    `json:"email"`
	DisplayName    string    `json:"displayName"`
	Status         string    `json:"status"` // active | disabled
	ExternalSource string    `json:"externalSource,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
}

type IAMGroup struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspaceId"`
	Name          string    `json:"name"`
	ParentGroupID string    `json:"parentGroupId,omitempty"`
	Description   string    `json:"description,omitempty"`
	ExternalID    string    `json:"externalId,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

type IAMGroupMember struct {
	GroupID     string    `json:"groupId"`
	WorkspaceID string    `json:"workspaceId"`
	UserID      string    `json:"userId"`
	AddedAt     time.Time `json:"addedAt"`
}

type IAMToken struct {
	ID             string     `json:"id"`
	WorkspaceID    string     `json:"workspaceId"`
	Name           string     `json:"name"`
	PrincipalID    string     `json:"principalId"`
	TokenType      string     `json:"tokenType"` // pat | service_account
	TokenPrefix    string     `json:"tokenPrefix"`
	TokenHash      string     `json:"-"`
	AllowedActions []string   `json:"allowedActions"`
	TargetScope    string     `json:"targetScope"` // "*" or prefix e.g. "T-STG-"
	ExpiresAt      time.Time  `json:"expiresAt"`
	RevokedAt      *time.Time `json:"revokedAt,omitempty"`
	CreatedBy      string     `json:"createdBy"`
	CreatedAt      time.Time  `json:"createdAt"`
}

type ABACRule struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspaceId"`
	Name         string    `json:"name"`
	Subject      string    `json:"subject"`      // user, role, "group:<name>", or "*"
	Effect       string    `json:"effect"`       // allow | deny
	Action       string    `json:"action"`       // action or "*"
	Environment  string    `json:"environment"`  // "", "*", "prod", "staging", "dev", "demo"
	IsProduction string    `json:"isProduction"` // "", "any", "true", "false"
	Tier         string    `json:"tier"`         // "", "*", "P0", "P1"
	Owner        string    `json:"owner"`        // "", "*"
	CreatedBy    string    `json:"createdBy"`
	CreatedAt    time.Time `json:"createdAt"`
}

type FieldMaskPolicy struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspaceId"`
	RoleName      string    `json:"roleName"`
	TablePattern  string    `json:"tablePattern"`
	ColumnPattern string    `json:"columnPattern"`
	MaskMode      string    `json:"maskMode"` // mask | unmask
	Reason        string    `json:"reason,omitempty"`
	UpdatedBy     string    `json:"updatedBy"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type WorkspaceEditionOverride struct {
	WorkspaceID string    `json:"workspaceId"`
	Edition     string    `json:"edition"` // personal | team | enterprise
	MaxTargets  int       `json:"maxTargets"`
	MaxUsers    int       `json:"maxUsers"`
	Reason      string    `json:"reason,omitempty"`
	UpdatedBy   string    `json:"updatedBy"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// PolicyRevisionProvider exposes a fast monotonic revision counter bumped on local policy/ABAC/group writes.
type PolicyRevisionProvider interface {
	PolicyRevision() uint64
}

type EnterpriseIAMStore interface {
	UpsertIAMUser(ctx context.Context, u IAMUser) error
	ListIAMUsers(ctx context.Context, workspaceID string) ([]IAMUser, error)
	SetIAMUserStatus(ctx context.Context, workspaceID, id, status string) error

	UpsertIAMGroup(ctx context.Context, g IAMGroup) error
	ListIAMGroups(ctx context.Context, workspaceID string) ([]IAMGroup, error)
	AddIAMGroupMember(ctx context.Context, m IAMGroupMember) error
	RemoveIAMGroupMember(ctx context.Context, workspaceID, groupID, userID string) error
	ListIAMGroupMembers(ctx context.Context, workspaceID, groupID string) ([]IAMGroupMember, error)
	ListUserGroups(ctx context.Context, workspaceID, userID string) ([]IAMGroup, error)

	CreateIAMToken(ctx context.Context, tok IAMToken) error
	ListIAMTokens(ctx context.Context, workspaceID string) ([]IAMToken, error)
	GetIAMTokenByHash(ctx context.Context, tokenHash string) (IAMToken, error)
	RevokeIAMToken(ctx context.Context, workspaceID, id string, revokedAt time.Time) error

	UpsertABACRule(ctx context.Context, r ABACRule) error
	ListABACRules(ctx context.Context, workspaceID string) ([]ABACRule, error)
	DeleteABACRule(ctx context.Context, workspaceID, id string) error

	UpsertFieldMaskPolicy(ctx context.Context, p FieldMaskPolicy) error
	ListFieldMaskPolicies(ctx context.Context, workspaceID string) ([]FieldMaskPolicy, error)
	DeleteFieldMaskPolicy(ctx context.Context, workspaceID, id string) error

	UpsertWorkspaceEditionOverride(ctx context.Context, ov WorkspaceEditionOverride) error
	GetWorkspaceEditionOverride(ctx context.Context, workspaceID string) (WorkspaceEditionOverride, error)
	ListWorkspaceEditionOverrides(ctx context.Context) ([]WorkspaceEditionOverride, error)
	DeleteWorkspaceEditionOverride(ctx context.Context, workspaceID string) error
}
