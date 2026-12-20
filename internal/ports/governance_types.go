package ports

import (
	"context"
	"time"
)

// --- P1-Depth Governance & Observability Domain Objects (CAT-05, IAM-09, OBS-05, PLT-05, RUN-03) ---

type ResourceRelation struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspaceId"`
	ProjectID    string    `json:"projectId"`
	FromKind     string    `json:"fromKind"` // service | target | gateway_route
	FromID       string    `json:"fromId"`
	ToKind       string    `json:"toKind"` // datasource | service | host | gateway_route
	ToID         string    `json:"toId"`
	RelationType string    `json:"relationType"` // depends_on | calls | routes_to | runs_on
	Source       string    `json:"source"`       // manual | synced
	CreatedAt    time.Time `json:"createdAt"`
}

type ImpactNode struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	Depth        int    `json:"depth"` // 1 = direct, >=2 = indirect
	RelationType string `json:"relationType"`
}

type ImpactReport struct {
	ResourceKind string       `json:"resourceKind"`
	ResourceID   string       `json:"resourceId"`
	DirectCount  int          `json:"directCount"`
	TotalCount   int          `json:"totalCount"`
	Impacted     []ImpactNode `json:"impacted"`
}

type ApprovalPolicy struct {
	ID                string    `json:"id"`
	WorkspaceID       string    `json:"workspaceId"`
	Name              string    `json:"name"`
	Version           int       `json:"version"`
	Environment       string    `json:"environment"` // * | test | staging | prod
	ServiceTier       string    `json:"serviceTier"` // * | P0 | P1 | P2
	Action            string    `json:"action"`      // * | release.execute | db.ticket.execute
	Mode              string    `json:"mode"`        // auto_allow | single_approve | multi_countersign | deny
	RequiredApprovals int       `json:"requiredApprovals"`
	ApproverRoles     []string  `json:"approverRoles,omitempty"`
	CreatedAt         time.Time `json:"createdAt"`
}

type PolicyEvaluation struct {
	MatchedPolicyID   string   `json:"matchedPolicyId"`
	PolicyVersion     int      `json:"policyVersion"`
	Mode              string   `json:"mode"`
	RequiredApprovals int      `json:"requiredApprovals"`
	ApproverRoles     []string `json:"approverRoles,omitempty"`
	Reason            string   `json:"reason"`
}

type ApprovalVote struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	ApprovalID  string    `json:"approvalId"`
	VoterID     string    `json:"voterId"`
	Decision    string    `json:"decision"` // approved | rejected
	Comment     string    `json:"comment,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

type AlertIncident struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	ProjectID   string    `json:"projectId"`
	TargetID    string    `json:"targetId,omitempty"`
	Fingerprint string    `json:"fingerprint"`
	Severity    string    `json:"severity"` // info | warning | critical
	Summary     string    `json:"summary"`
	Status      string    `json:"status"` // firing | silenced | acked | resolved
	RepeatCount int       `json:"repeatCount"`
	AckBy       string    `json:"ackBy,omitempty"`
	SilenceID   string    `json:"silenceId,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type AlertSilence struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	ProjectID   string    `json:"projectId"`
	TargetID    string    `json:"targetId"` // * or specific targetId
	Reason      string    `json:"reason"`
	CreatedBy   string    `json:"createdBy"`
	StartsAt    time.Time `json:"startsAt"`
	EndsAt      time.Time `json:"endsAt"`
}

type PlatformMetrics struct {
	InstanceID     string           `json:"instanceId"`
	StorageDriver  string           `json:"storageDriver"`
	JobsByStatus   map[string]int   `json:"jobsByStatus"`
	ActiveNodes    int              `json:"activeNodes"`
	TotalPlugins   int              `json:"totalPlugins"`
	EnabledPlugins int              `json:"enabledPlugins"`
	FiringAlerts   int              `json:"firingAlerts"`
	CheckedAt      time.Time        `json:"checkedAt"`
}

// GovernanceStore persists P1-Depth governance, topology, policy, and alert entities identically across SQLite & PG16.
type GovernanceStore interface {
	CreateResourceRelation(ctx context.Context, r ResourceRelation) error
	ListResourceRelations(ctx context.Context, workspaceID string) ([]ResourceRelation, error)

	CreateApprovalPolicy(ctx context.Context, p ApprovalPolicy) error
	ListApprovalPolicies(ctx context.Context, workspaceID string) ([]ApprovalPolicy, error)
	CreateApprovalVote(ctx context.Context, v ApprovalVote) error
	ListApprovalVotes(ctx context.Context, workspaceID, approvalID string) ([]ApprovalVote, error)

	UpsertAlertIncident(ctx context.Context, a AlertIncident) (AlertIncident, error)
	ListAlertIncidents(ctx context.Context, workspaceID string) ([]AlertIncident, error)
	AckAlertIncident(ctx context.Context, workspaceID, id, actorID string) error
	CreateAlertSilence(ctx context.Context, s AlertSilence) error
	ListAlertSilences(ctx context.Context, workspaceID string) ([]AlertSilence, error)

	CountJobsByStatus(ctx context.Context, workspaceID string) (map[string]int, error)
}
