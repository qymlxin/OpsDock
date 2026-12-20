package ports

import (
	"context"
	"time"
)

// --- v0.7.0 Full Appendix A Ecosystem Completion Domain Types ---

// OBS-08: Incident Response & Postmortem
type Incident struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspaceId"`
	ServiceID       string    `json:"serviceId"`
	Severity        string    `json:"severity"` // sev1 | sev2 | sev3
	Commander       string    `json:"commander"`
	OnCall          string    `json:"onCall"`
	LinkedReleaseID string    `json:"linkedReleaseId,omitempty"`
	Summary         string    `json:"summary"`
	ActionItems     []string  `json:"actionItems"`
	Status          string    `json:"status"` // open | mitigated | postmortem_done
	CreatedAt       time.Time `json:"createdAt"`
}

// OBS-09: SLO & Error Budget
type SLODefinition struct {
	ID                 string    `json:"id"`
	WorkspaceID        string    `json:"workspaceId"`
	ServiceID          string    `json:"serviceId"`
	TargetAvailability float64   `json:"targetAvailability"` // e.g. 99.9
	BudgetRemainingPct float64   `json:"budgetRemainingPct"` // 0..100
	TrafficState       string    `json:"trafficState"`       // normal | no_traffic | no_data
	ReleaseRestricted  bool      `json:"releaseRestricted"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

// OBS-07: Trace & Error Correlation (Sensitive Fields Masked)
type TraceCorrelation struct {
	TraceID        string            `json:"traceId"`
	ServiceID      string            `json:"serviceId"`
	ServiceVersion string            `json:"serviceVersion"`
	ErrorSummary   string            `json:"errorSummary"`
	MaskedHeaders  map[string]string `json:"maskedHeaders"`
	CorrelatedAt   time.Time         `json:"correlatedAt"`
}

// DB-14: Message Queue Governance (Kafka / RabbitMQ)
type MQTopic struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspaceId"`
	Broker        string    `json:"broker"` // kafka | rabbitmq
	Topic         string    `json:"topic"`
	ConsumerGroup string    `json:"consumerGroup"`
	Lag           int64     `json:"lag"`
	DLQCount      int64     `json:"dlqCount"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type MQReplayResult struct {
	TopicID          string `json:"topicId"`
	ImpactedMessages int64  `json:"impactedMessages"`
	OffsetApproved   bool   `json:"offsetApproved"`
	IdempotencyAck   bool   `json:"idempotencyAck"`
	Status           string `json:"status"` // replayed | blocked
	Message          string `json:"message"`
}

// DB-10: Business DB Backup & Restore Drill (Backup vs Restore Counted Separately)
type DBRestoreDrill struct {
	ID                string    `json:"id"`
	WorkspaceID       string    `json:"workspaceId"`
	DataSourceID      string    `json:"dataSourceId"`
	BackupSuccess     bool      `json:"backupSuccess"`
	IsolatedRestoreOK bool      `json:"isolatedRestoreOk"`
	RecoverySeconds   int       `json:"recoverySeconds"`
	ProdSwitchApprID  string    `json:"prodSwitchApprovalId,omitempty"`
	ExecutedAt        time.Time `json:"executedAt"`
}

// DB-11: Multi-Dialect Capability Matrix
type DialectCapability struct {
	Engine      string `json:"engine"`
	Connect     bool   `json:"connect"`
	ReadQuery   bool   `json:"readQuery"`
	ASTParse    bool   `json:"astParse"`
	Audit       bool   `json:"audit"`
	DMLWrite    bool   `json:"dmlWrite"`
	Restore     bool   `json:"restore"`
	Unsupported string `json:"unsupportedNote,omitempty"`
}

// DB-13: Multi-Tenant Row-Level Security Check
type TenantRLSCheck struct {
	DataSourceID        string `json:"dataSourceId"`
	SessionTenant       string `json:"sessionTenant"`
	RequestedTenant     string `json:"requestedTenant"`
	ConnectionReused    bool   `json:"connectionReused"`
	Allowed             bool   `json:"allowed"`
	Reason              string `json:"reason"`
}

// TPL-08: External Config Center Sync (Nacos / Apollo)
type ExternalConfigSync struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspaceId"`
	Provider       string    `json:"provider"` // nacos | apollo
	ConfigKey      string    `json:"configKey"`
	SingleWriter   string    `json:"singleWriter"` // opsdock | external
	ExpectedDigest string    `json:"expectedDigest"`
	ActualDigest   string    `json:"actualDigest"`
	DriftDetected  bool      `json:"driftDetected"`
	Status         string    `json:"status"` // in_sync | drift_blocked | confirmed_sync
	UpdatedAt      time.Time `json:"updatedAt"`
}

// RUN-10: K8s CRD Health & Ownership Check
type CRDCheckResult struct {
	CRDName           string `json:"crdName"`
	ControllerHealthy bool   `json:"controllerHealthy"`
	MutatesClusterCRD bool   `json:"mutatesClusterCrd"`
	Allowed           bool   `json:"allowed"`
	Reason            string `json:"reason"`
}

// RUN-11: GitOps Sync State (Argo CD / Flux)
type GitOpsSyncState struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspaceId"`
	Tool          string    `json:"tool"` // argocd | flux
	Application   string    `json:"application"`
	GitMerged     bool      `json:"gitMerged"`
	WorkloadReady bool      `json:"workloadReady"`
	ReleaseStatus string    `json:"releaseStatus"` // synced | waiting_workload | degraded
	CheckedAt     time.Time `json:"checkedAt"`
}

// GW-04 & GW-05: Caddy/Kong Diff & Traffic Protection Policy
type GatewayAdapterDiff struct {
	Adapter             string   `json:"adapter"` // caddy | kong
	Instance            string   `json:"instance"`
	SupportedFeatures   []string `json:"supportedFeatures"`
	UnauthorizedDeletes []string `json:"unauthorizedDeletes"`
	Blocked             bool     `json:"blocked"`
}

type TrafficPolicyCheck struct {
	Method          string   `json:"method"`
	Path            string   `json:"path"`
	Retries         int      `json:"retries"`
	RateLimitRPS    int      `json:"rateLimitRps"`
	TimeoutMS       int      `json:"timeoutMs"`
	NonIdempotent   bool     `json:"nonIdempotent"`
	Warnings        []string `json:"warnings"`
}

// OPS-09: OS Baseline & Batched Patching
type OSPatchBatch struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspaceId"`
	BatchName       string    `json:"batchName"`
	BaselineVersion string    `json:"baselineVersion"`
	TargetNodes     []string  `json:"targetNodes"`
	FailedNodes     []string  `json:"failedNodes"`
	IncompleteNodes []string  `json:"incompleteNodes"`
	Status          string    `json:"status"` // completed | paused_on_failure
	UpdatedAt       time.Time `json:"updatedAt"`
}

// CI-09: Build Runner Queue Priority & Project Quota Isolation
type RunnerQuotaPool struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspaceId"`
	ProjectID      string    `json:"projectId"`
	Labels         []string  `json:"labels"`
	Priority       int       `json:"priority"`
	MaxConcurrent  int       `json:"maxConcurrent"`
	ActiveJobs     int       `json:"activeJobs"`
	ProtectedPool  bool      `json:"protectedPool"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// IAM-08: Secret & Certificate Rotation
type CredentialRotation struct {
	ID               string    `json:"id"`
	WorkspaceID      string    `json:"workspaceId"`
	Kind             string    `json:"kind"` // ssh_key | tls_cert | db_cred | api_key
	TargetID         string    `json:"targetId"`
	NewCredVerified  bool      `json:"newCredVerified"`
	OldCredRetired   bool      `json:"oldCredRetired"`
	RemainingTargets []string  `json:"remainingTargets"`
	Status           string    `json:"status"` // in_progress | completed
	UpdatedAt        time.Time `json:"updatedAt"`
}

// IAM-12: Audit Retention & Self-Audited Export
type AuditExportArchive struct {
	ExportID      string    `json:"exportId"`
	WorkspaceID   string    `json:"workspaceId"`
	ExportedBy    string    `json:"exportedBy"`
	RetentionDays int       `json:"retentionDays"`
	EventCount    int       `json:"eventCount"`
	ArchiveSHA256 string    `json:"archiveSha256"`
	ExportedAt    time.Time `json:"exportedAt"`
}

type EcosystemStore interface {
	UpsertIncident(ctx context.Context, inc Incident) error
	ListIncidents(ctx context.Context, workspaceID string) ([]Incident, error)

	UpsertSLO(ctx context.Context, slo SLODefinition) error
	ListSLOs(ctx context.Context, workspaceID string) ([]SLODefinition, error)

	UpsertMQTopic(ctx context.Context, t MQTopic) error
	ListMQTopics(ctx context.Context, workspaceID string) ([]MQTopic, error)

	CreateDBRestoreDrill(ctx context.Context, d DBRestoreDrill) error
	ListDBRestoreDrills(ctx context.Context, workspaceID string) ([]DBRestoreDrill, error)

	UpsertExternalConfigSync(ctx context.Context, cfg ExternalConfigSync) error
	ListExternalConfigSyncs(ctx context.Context, workspaceID string) ([]ExternalConfigSync, error)

	UpsertGitOpsSyncState(ctx context.Context, g GitOpsSyncState) error
	ListGitOpsSyncStates(ctx context.Context, workspaceID string) ([]GitOpsSyncState, error)

	UpsertOSPatchBatch(ctx context.Context, b OSPatchBatch) error
	ListOSPatchBatches(ctx context.Context, workspaceID string) ([]OSPatchBatch, error)

	UpsertRunnerQuotaPool(ctx context.Context, q RunnerQuotaPool) error
	ListRunnerQuotaPools(ctx context.Context, workspaceID string) ([]RunnerQuotaPool, error)

	UpsertCredentialRotation(ctx context.Context, r CredentialRotation) error
	ListCredentialRotations(ctx context.Context, workspaceID string) ([]CredentialRotation, error)
}
