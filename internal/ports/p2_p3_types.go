package ports

import (
	"context"
	"time"
)

// --- v0.4.0 P2-OpsGov Domain Objects (CAT-07/08, OPS-07/08, DB-09, GW-06/08, RUN-09/12) ---

type ServiceLifecycle struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspaceId"`
	ServiceID     string    `json:"serviceId"`
	Purpose       string    `json:"purpose"`
	CostCenter    string    `json:"costCenter"`
	RetentionDays int       `json:"retentionDays"`
	Status        string    `json:"status"` // active | decommissioned
	UpdatedAt     time.Time `json:"updatedAt"`
}

type EphemeralEnv struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspaceId"`
	Branch      string     `json:"branch"`
	PRNumber    int        `json:"prNumber"`
	Namespace   string     `json:"namespace"`
	Domain      string     `json:"domain"`
	Status      string     `json:"status"` // running | reclaimed
	CreatedAt   time.Time  `json:"createdAt"`
	ReclaimedAt *time.Time `json:"reclaimedAt,omitempty"`
}

type ScheduledJob struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspaceId"`
	Name         string    `json:"name"`
	CronExpr     string    `json:"cronExpr"`
	Timezone     string    `json:"timezone"`
	TemplateID   string    `json:"templateId"`
	Dangerous    bool      `json:"dangerous"`
	MissedPolicy string    `json:"missedPolicy"` // skip | hold_confirm
	Status       string    `json:"status"`       // scheduled | pending_confirmation | completed
	UpdatedAt    time.Time `json:"updatedAt"`
}

type FileDistribution struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	TargetHost  string    `json:"targetHost"`
	DestPath    string    `json:"destPath"`
	SHA256      string    `json:"sha256"`
	BackupPath  string    `json:"backupPath"`
	Status      string    `json:"status"` // verified | failed | blocked
	Verified    bool      `json:"verified"`
	CreatedAt   time.Time `json:"createdAt"`
}

type APIContract struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspaceId"`
	ServiceID       string    `json:"serviceId"`
	Version         string    `json:"version"`
	RequiredFields  []string  `json:"requiredFields"`
	Consumers       []string  `json:"consumers"`
	BreakingChanges []string  `json:"breakingChanges"`
	CreatedAt       time.Time `json:"createdAt"`
}

type ThirdPartyAPI struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspaceId"`
	ServiceID    string    `json:"serviceId"`
	Vendor       string    `json:"vendor"`
	CredRef      string    `json:"credRef"` // env: or file: ONLY
	DailyQuota   int       `json:"dailyQuota"`
	UsedQuota    int       `json:"usedQuota"`
	KeyExpiresAt time.Time `json:"keyExpiresAt"`
	Status       string    `json:"status"` // healthy | expiring_soon | quota_high
	UpdatedAt    time.Time `json:"updatedAt"`
}

type DBDiagnosticSession struct {
	SessionID   string  `json:"sessionId"`
	User        string  `json:"user"`
	State       string  `json:"state"`
	DurationSec float64 `json:"durationSec"`
	QuerySample string  `json:"querySample"`
}

type DBDiagnosticReport struct {
	DataSourceID string                `json:"dataSourceId"`
	Engine       string                `json:"engine"`
	Sessions     []DBDiagnosticSession `json:"sessions"`
	CheckedAt    time.Time             `json:"checkedAt"`
}

type DBSessionKillResult struct {
	DataSourceID string `json:"dataSourceId"`
	SessionID    string `json:"sessionId"`
	Terminated   bool   `json:"terminated"`
	Message      string `json:"message"`
}

type HelmDiffResult struct {
	Chart            string   `json:"chart"`
	Version          string   `json:"version"`
	Digest           string   `json:"digest"`
	IrreversibleHook []string `json:"irreversibleHooks"`
	ChangedResources []string `json:"changedResources"`
}

type NodeMaintenanceCheck struct {
	NodeName         string   `json:"nodeName"`
	SafeToDrain      bool     `json:"safeToDrain"`
	ImpactedServices []string `json:"impactedServices"`
	Reason           string   `json:"reason"`
}

// --- v0.5.0 P3 Edge, Self-Healing & Enterprise Resilience Domain Objects ---

type EdgeNode struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspaceId"`
	Region         string    `json:"region"`
	Site           string    `json:"site"`
	DeviceGroup    string    `json:"deviceGroup"`
	Arch           string    `json:"arch"`
	CurrentVersion string    `json:"currentVersion"`
	Online         bool      `json:"online"`
	BusyWindow     bool      `json:"busyWindow"`
	LastSeenAt     time.Time `json:"lastSeenAt"`
}

type EdgeRollout struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspaceId"`
	TargetGroup    string    `json:"targetGroup"`
	Version        string    `json:"version"`
	Arch           string    `json:"arch"`
	MaxConcurrency int       `json:"maxConcurrency"`
	ExpiresAt      time.Time `json:"expiresAt"`
	ForceReboot    bool      `json:"forceReboot"`
	Status         string    `json:"status"` // active | expired | completed
	CreatedAt      time.Time `json:"createdAt"`
}

type EdgeSyncDecision struct {
	NodeID          string   `json:"nodeId"`
	AppliedVersions []string `json:"appliedVersions"`
	SkippedExpired  []string `json:"skippedExpired"`
	DeferredBusy    []string `json:"deferredBusy"`
	ArchMismatch    []string `json:"archMismatch"`
}

type RemediationRule struct {
	ID               string    `json:"id"`
	WorkspaceID      string    `json:"workspaceId"`
	AlertFingerprint string    `json:"alertFingerprint"`
	RunbookID        string    `json:"runbookId"`
	CooldownSec      int       `json:"cooldownSec"`
	MaxRetries       int       `json:"maxRetries"`
	TriggerCount     int       `json:"triggerCount"`
	CircuitOpen      bool      `json:"circuitOpen"`
	LastActionAt     time.Time `json:"lastActionAt"`
	Status           string    `json:"status"` // armed | escalated_human
}

type RemediationTriggerResult struct {
	RuleID         string `json:"ruleId"`
	Executed       bool   `json:"executed"`
	EscalatedHuman bool   `json:"escalatedHuman"`
	CircuitOpen    bool   `json:"circuitOpen"`
	TriggerCount   int    `json:"triggerCount"`
	Reason         string `json:"reason"`
}

type IaCPlan struct {
	ID                string    `json:"id"`
	WorkspaceID       string    `json:"workspaceId"`
	Provider          string    `json:"provider"` // terraform | opentofu
	PlanDigest        string    `json:"planDigest"`
	EstimatedDeltaUSD float64   `json:"estimatedDeltaUsd"`
	DestroyCount      int       `json:"destroyCount"`
	BackupVerified    bool      `json:"backupVerified"`
	ApprovalID        string    `json:"approvalId"`
	Status            string    `json:"status"` // pending_approval | approved | applied | stale
	CreatedAt         time.Time `json:"createdAt"`
}

type DRDrill struct {
	ID                string    `json:"id"`
	WorkspaceID       string    `json:"workspaceId"`
	SourceRegion      string    `json:"sourceRegion"`
	TargetRegion      string    `json:"targetRegion"`
	RPOSeconds        int       `json:"rpoSeconds"`
	RTOSeconds        int       `json:"rtoSeconds"`
	ReplicationLagSec int       `json:"replicationLagSec"`
	ConsistencyOK     bool      `json:"consistencyOk"`
	Status            string    `json:"status"` // passed | warning
	ExecutedAt        time.Time `json:"executedAt"`
}

type GatewayMigrationCheck struct {
	SourceGateway        string   `json:"sourceGateway"`
	TargetGateway        string   `json:"targetGateway"`
	IncompatiblePolicies []string `json:"incompatiblePolicies"`
	Compatible           bool     `json:"compatible"`
}

// ExtendedStore persists v0.4.0 (P2-OpsGov) and v0.5.0 (P3) entities identically on SQLite and PostgreSQL 16.
type ExtendedStore interface {
	UpsertServiceLifecycle(ctx context.Context, sl ServiceLifecycle) error
	ListServiceLifecycles(ctx context.Context, workspaceID string) ([]ServiceLifecycle, error)

	CreateEphemeralEnv(ctx context.Context, env EphemeralEnv) error
	ListEphemeralEnvs(ctx context.Context, workspaceID string) ([]EphemeralEnv, error)
	ReclaimEphemeralEnv(ctx context.Context, workspaceID, id string, at time.Time) error

	UpsertScheduledJob(ctx context.Context, j ScheduledJob) error
	ListScheduledJobs(ctx context.Context, workspaceID string) ([]ScheduledJob, error)

	CreateFileDistribution(ctx context.Context, fd FileDistribution) error
	ListFileDistributions(ctx context.Context, workspaceID string) ([]FileDistribution, error)

	CreateAPIContract(ctx context.Context, c APIContract) error
	ListAPIContracts(ctx context.Context, workspaceID string) ([]APIContract, error)

	UpsertThirdPartyAPI(ctx context.Context, api ThirdPartyAPI) error
	ListThirdPartyAPIs(ctx context.Context, workspaceID string) ([]ThirdPartyAPI, error)

	UpsertEdgeNode(ctx context.Context, n EdgeNode) error
	ListEdgeNodes(ctx context.Context, workspaceID string) ([]EdgeNode, error)
	CreateEdgeRollout(ctx context.Context, r EdgeRollout) error
	ListEdgeRollouts(ctx context.Context, workspaceID string) ([]EdgeRollout, error)

	UpsertRemediationRule(ctx context.Context, r RemediationRule) error
	ListRemediationRules(ctx context.Context, workspaceID string) ([]RemediationRule, error)

	UpsertIaCPlan(ctx context.Context, p IaCPlan) error
	ListIaCPlans(ctx context.Context, workspaceID string) ([]IaCPlan, error)

	CreateDRDrill(ctx context.Context, d DRDrill) error
	ListDRDrills(ctx context.Context, workspaceID string) ([]DRDrill, error)
}
