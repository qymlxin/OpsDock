package ports

import (
	"context"
	"time"

	"example.com/opsdock/internal/kernel"
)

// Domain entities shared across modules, adapters, and plugins.

type Workspace struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

type Project struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Name        string    `json:"name"`
	Owner       string    `json:"owner"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Service struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	ProjectID   string    `json:"projectId"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Owner       string    `json:"owner"`
	OnCallGroup string    `json:"onCallGroup,omitempty"`
	RepoURL     string    `json:"repoUrl,omitempty"`
	CISource    string    `json:"ciSource,omitempty"`
	Tier        string    `json:"tier,omitempty"` // P0, P1, P2
	Revision    int       `json:"revision"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type DeploymentUnit struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	ServiceID   string    `json:"serviceId"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"` // api, consumer, cron, worker
	Deployer    string    `json:"deployer"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Target struct {
	ID              string         `json:"id"`
	WorkspaceID     string         `json:"workspaceId"`
	ProjectID       string         `json:"projectId"`
	ServiceID       string         `json:"serviceId,omitempty"`
	UnitID          string         `json:"unitId,omitempty"`
	Name            string         `json:"name"`
	Environment     string         `json:"environment"` // dev, test, staging, prod, demo
	Cluster         string         `json:"cluster,omitempty"`
	Namespace       string         `json:"namespace,omitempty"`
	Deployer        string         `json:"deployer"`
	NetworkZone     string         `json:"networkZone,omitempty"`
	IsProduction    bool           `json:"isProduction"`
	BindingRevision int            `json:"bindingRevision"`
	Facts           map[string]any `json:"facts"`
	CurrentBindings map[string]any `json:"currentBindings,omitempty"`
	CreatedAt       time.Time      `json:"createdAt"`
	UpdatedAt       time.Time      `json:"updatedAt"`
}

type MaterialType struct {
	ID              string   `json:"id"`
	ContractVersion int      `json:"contractVersion"`
	OwnerPlugin     string   `json:"ownerPlugin"`
	DisplayName     string   `json:"displayName"`
	Family          string   `json:"family"`
	Actions         []string `json:"actions"`
	SchemaVersion   int      `json:"schemaVersion"`
	UIComponent     string   `json:"uiComponent,omitempty"`
	Active          bool     `json:"active"`
}

type MaterialSchema struct {
	TypeID        string    `json:"typeId"`
	SchemaVersion int       `json:"schemaVersion"`
	SchemaJSON    string    `json:"schemaJson"`
	UIHintsJSON   string    `json:"uiHintsJson,omitempty"`
	Digest        string    `json:"digest"`
	CreatedAt     time.Time `json:"createdAt"`
}

type Material struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	ProjectID   string    `json:"projectId"`
	TypeID      string    `json:"typeId"`
	Name        string    `json:"name"`
	Owner       string    `json:"owner"`
	Status      string    `json:"status"` // active, deprecated, revoked
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type MaterialVersion struct {
	ID            string         `json:"versionId"`
	WorkspaceID   string         `json:"workspaceId"`
	ProjectID     string         `json:"projectId"`
	MaterialID    string         `json:"materialId"`
	TypeID        string         `json:"typeId"`
	Tag           string         `json:"tag,omitempty"`
	SchemaVersion int            `json:"schemaVersion"`
	Source        string         `json:"source"`
	ContentRef    string         `json:"contentRef"`
	Digest        string         `json:"digest"`
	Metadata      map[string]any `json:"metadata,omitempty"`
	Requires      map[string]any `json:"requires,omitempty"`
	Status        string         `json:"status"` // active, deprecated, revoked, quarantined
	CreatedBy     string         `json:"createdBy"`
	CreatedAt     time.Time      `json:"createdAt"`
}

type MaterialBinding struct {
	Name       string   `json:"name" yaml:"name"`
	Type       string   `json:"type" yaml:"type"`
	MaterialID string   `json:"materialId" yaml:"materialId"`
	VersionID  string   `json:"versionId" yaml:"versionId"`
	DependsOn  []string `json:"dependsOn,omitempty" yaml:"dependsOn,omitempty"`
}

type TargetOverride struct {
	VersionID string `json:"versionId" yaml:"versionId"`
}

type BundleTarget struct {
	ID                string                    `json:"id" yaml:"id"`
	BindingRevision   int                       `json:"bindingRevision" yaml:"bindingRevision"`
	Environment       string                    `json:"environment,omitempty" yaml:"environment,omitempty"`
	Cluster           string                    `json:"cluster,omitempty" yaml:"cluster,omitempty"`
	Namespace         string                    `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	Overrides         map[string]any            `json:"overrides,omitempty" yaml:"overrides,omitempty"`
	MaterialOverrides map[string]TargetOverride `json:"materialOverrides,omitempty" yaml:"materialOverrides,omitempty"`
}

type ReleaseBatch struct {
	Targets []string `json:"targets" yaml:"targets"`
}

type ReleasePolicy struct {
	Batches          []ReleaseBatch `json:"batches" yaml:"batches"`
	OnHealthFailure  string         `json:"onHealthFailure" yaml:"onHealthFailure"`
	OnMissingMetrics string         `json:"onMissingMetrics" yaml:"onMissingMetrics"`
	RollbackScope    string         `json:"rollbackScope" yaml:"rollbackScope"`
}

type ReleaseBundleSpec struct {
	APIVersion string            `json:"apiVersion" yaml:"apiVersion"`
	Kind       string            `json:"kind" yaml:"kind"`
	Service    string            `json:"service" yaml:"service"`
	Unit       string            `json:"unit" yaml:"unit"`
	Materials  []MaterialBinding `json:"materials" yaml:"materials"`
	Defaults   map[string]any    `json:"defaults,omitempty" yaml:"defaults,omitempty"`
	Targets    []BundleTarget    `json:"targets" yaml:"targets"`
	Release    ReleasePolicy     `json:"release" yaml:"release"`
}

type MaterialBundle struct {
	ID          string            `json:"id"`
	WorkspaceID string            `json:"workspaceId"`
	ProjectID   string            `json:"projectId"`
	ServiceID   string            `json:"serviceId"`
	UnitID      string            `json:"unitId"`
	Revision    int               `json:"revision"`
	Spec        ReleaseBundleSpec `json:"spec"`
	Digest      string            `json:"digest"`
	CreatedBy   string            `json:"createdBy"`
	CreatedAt   time.Time         `json:"createdAt"`
}

type EffectiveBinding struct {
	RoleName      string         `json:"roleName"`
	Type          string         `json:"type"`
	MaterialID    string         `json:"materialId"`
	VersionID     string         `json:"versionId"`
	Digest        string         `json:"digest"`
	SchemaVersion int            `json:"schemaVersion"`
	Source        string         `json:"source"` // common | override
	Metadata      map[string]any `json:"metadata,omitempty"`
	Requires      map[string]any `json:"requires,omitempty"`
	Reversible    bool           `json:"reversible"`
	RiskNotes     []string       `json:"riskNotes,omitempty"`
}

type TargetPlan struct {
	TargetID         string                      `json:"targetId"`
	Environment      string                      `json:"environment,omitempty"`
	Cluster          string                      `json:"cluster,omitempty"`
	Namespace        string                      `json:"namespace,omitempty"`
	IsProduction     bool                        `json:"isProduction"`
	BindingRevision  int                         `json:"bindingRevision"`
	EffectiveConfig  map[string]any              `json:"effectiveConfig,omitempty"`
	ConfigSources    map[string]string           `json:"configSources,omitempty"`
	Bindings         map[string]EffectiveBinding `json:"bindings"`
	BaselineBindings map[string]string           `json:"baselineBindings,omitempty"`
	ChangedRoles     []string                    `json:"changedRoles"`
	RollbackScope    string                      `json:"rollbackScope"`
	Reversible       bool                        `json:"reversible"`
	ManualNotes      []string                    `json:"manualNotes,omitempty"`
	RenderedDiff     string                      `json:"renderedDiff,omitempty"`
	SharedSteps      []PlannedStep               `json:"sharedSteps,omitempty"`
}

type PlannedStep struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"` // shared-migration | deploy | verify | job
	ResourceID     string `json:"resourceId"`
	TargetID       string `json:"targetId,omitempty"`
	RoleName       string `json:"roleName,omitempty"`
	MaterialID     string `json:"materialId,omitempty"`
	VersionID      string `json:"versionId,omitempty"`
	Digest         string `json:"digest,omitempty"`
	Idempotent     bool   `json:"idempotent"`
	Reversible     bool   `json:"reversible"`
	ManualRecovery string `json:"manualRecovery,omitempty"`
}

type ReleasePlan struct {
	ID               string                `json:"id"`
	WorkspaceID      string                `json:"workspaceId"`
	ProjectID        string                `json:"projectId"`
	BundleID         string                `json:"bundleId"`
	BundleRevision   int                   `json:"bundleRevision"`
	ServiceID        string                `json:"serviceId"`
	UnitID           string                `json:"unitId"`
	PlanDigest       string                `json:"planDigest"`
	PolicyVersion    string                `json:"policyVersion"`
	ApprovalRequired bool                  `json:"approvalRequired"`
	ApprovalProvider string                `json:"approvalProvider,omitempty"`
	Batches          []ReleaseBatch        `json:"batches"`
	TargetPlans      map[string]TargetPlan `json:"targetPlans"`
	SharedSteps      []PlannedStep         `json:"sharedSteps,omitempty"`
	TopoOrder        []string              `json:"topoOrder"`
	RollbackScope    string                `json:"rollbackScope"`
	HasIrreversible  bool                  `json:"hasIrreversible"`
	ManualNotices    []string              `json:"manualNotices,omitempty"`
	Status           string                `json:"status"` // valid | blocked
	Diagnostics      []PlanDiagnostic      `json:"diagnostics,omitempty"`
	CreatedBy        string                `json:"createdBy"`
	CreatedAt        time.Time             `json:"createdAt"`
}

type PlanDiagnostic struct {
	Code     kernel.ErrorCode `json:"code"`
	Message  string           `json:"message"`
	Field    string           `json:"field,omitempty"`
	Binding  string           `json:"binding,omitempty"`
	TargetID string           `json:"targetId,omitempty"`
}

type ReleaseStatus string

const (
	ReleasePendingApproval ReleaseStatus = "pending_approval"
	ReleaseQueued          ReleaseStatus = "queued"
	ReleaseRunning         ReleaseStatus = "running"
	ReleaseVerifying       ReleaseStatus = "verifying"
	ReleasePaused          ReleaseStatus = "paused"
	ReleaseResultUnknown   ReleaseStatus = "result_unknown"
	ReleasePartialFailure  ReleaseStatus = "partial_failure"
	ReleaseFailed          ReleaseStatus = "failed"
	ReleaseRolledBack      ReleaseStatus = "rolled_back"
	ReleaseSucceeded       ReleaseStatus = "succeeded"
	ReleaseRejected        ReleaseStatus = "rejected"
	ReleaseCancelled       ReleaseStatus = "cancelled"
)

type ReleaseTargetState struct {
	ReleaseID        string            `json:"releaseId"`
	TargetID         string            `json:"targetId"`
	BatchIndex       int               `json:"batchIndex"`
	Status           string            `json:"status"` // pending | running | verifying | succeeded | failed | paused | result_unknown | rolled_back | skipped
	BaselineVersions map[string]string `json:"baselineVersions"`
	DesiredVersions  map[string]string `json:"desiredVersions"`
	ActualVersions   map[string]string `json:"actualVersions"`
	OperationID      string            `json:"operationId,omitempty"`
	ExternalRunID    string            `json:"externalRunId,omitempty"`
	HealthStatus     string            `json:"healthStatus,omitempty"`
	LastError        string            `json:"lastError,omitempty"`
	Evidence         string            `json:"evidence,omitempty"`
	UpdatedAt        time.Time         `json:"updatedAt"`
}

type Release struct {
	ID              string                        `json:"id"`
	WorkspaceID     string                        `json:"workspaceId"`
	ProjectID       string                        `json:"projectId"`
	PlanID          string                        `json:"planId"`
	PlanDigest      string                        `json:"planDigest"`
	ServiceID       string                        `json:"serviceId"`
	UnitID          string                        `json:"unitId"`
	Status          ReleaseStatus                 `json:"status"`
	Version         int                           `json:"version"`
	CurrentBatch    int                           `json:"currentBatch"`
	ApprovalID      string                        `json:"approvalId,omitempty"`
	IsRollback      bool                          `json:"isRollback,omitempty"`
	ParentReleaseID string                        `json:"parentReleaseId,omitempty"`
	RollbackScope   string                        `json:"rollbackScope,omitempty"`
	ExecutionLabel  string                        `json:"executionLabel,omitempty"` // e.g. "演练 (sandbox)"
	CreatedBy       string                        `json:"createdBy"`
	Targets         map[string]ReleaseTargetState `json:"targets,omitempty"`
	LastEventSeq    int64                         `json:"lastEventSeq"`
	AllowedActions  []string                      `json:"allowedActions,omitempty"`
	CreatedAt       time.Time                     `json:"createdAt"`
	UpdatedAt       time.Time                     `json:"updatedAt"`
}

type ApprovalStatus string

const (
	ApprovalPending   ApprovalStatus = "pending"
	ApprovalApproved  ApprovalStatus = "approved"
	ApprovalRejected  ApprovalStatus = "rejected"
	ApprovalWithdrawn ApprovalStatus = "withdrawn"
	ApprovalExpired   ApprovalStatus = "expired"
)

type Approval struct {
	ID            string         `json:"id"`
	WorkspaceID   string         `json:"workspaceId"`
	ProjectID     string         `json:"projectId"`
	ReleaseID     string         `json:"releaseId,omitempty"`
	PlanID        string         `json:"planId"`
	PlanDigest    string         `json:"planDigest"`
	PolicyVersion string         `json:"policyVersion"`
	Provider      string         `json:"provider"`
	ExternalID    string         `json:"externalId,omitempty"`
	DeepLink      string         `json:"deepLink,omitempty"`
	ApplicantID   string         `json:"applicantId"`
	ApproverID    string         `json:"approverId,omitempty"`
	Status        ApprovalStatus `json:"status"`
	Reason        string         `json:"reason,omitempty"`
	ExpiresAt     time.Time      `json:"expiresAt"`
	CreatedAt     time.Time      `json:"createdAt"`
	UpdatedAt     time.Time      `json:"updatedAt"`
}

type AuditEvent struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspaceId"`
	ProjectID     string    `json:"projectId,omitempty"`
	TargetID      string    `json:"targetId,omitempty"`
	ChangeID      string    `json:"changeId,omitempty"`
	ActorID       string    `json:"actorId"`
	ActorName     string    `json:"actorName,omitempty"`
	Action        string    `json:"action"`
	Resource      string    `json:"resource"`
	ResourceID    string    `json:"resourceId,omitempty"`
	Outcome       string    `json:"outcome"` // allow | deny | error | ok
	Reason        string    `json:"reason,omitempty"`
	RequestID     string    `json:"requestId,omitempty"`
	DetailsJSON   string    `json:"detailsJson,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

type ReleaseEvent struct {
	ReleaseID string    `json:"releaseId"`
	Seq       int64     `json:"seq"`
	EventType string    `json:"eventType"`
	TargetID  string    `json:"targetId,omitempty"`
	Payload   string    `json:"payload"`
	CreatedAt time.Time `json:"createdAt"`
}

type IdempotencyRecord struct {
	WorkspaceID  string
	ActorID      string
	Operation    string
	Key          string
	RequestHash  string
	StatusCode   int
	ResponseBody string
	CreatedAt    time.Time
}

type Job struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspaceId"`
	Kind            string    `json:"kind"` // release.execute | release.rollback | release.reconcile
	PluginID        string    `json:"pluginId"`
	PluginVersion   string    `json:"pluginVersion,omitempty"`
	NetworkZone     string    `json:"networkZone,omitempty"`
	ResourceKey     string    `json:"resourceKey"`
	OperationID     string    `json:"operationId"`
	PayloadJSON     string    `json:"payloadJson"`
	Status          string    `json:"status"` // pending | leased | completed | failed | unknown | cancelled
	OwnerNode       string    `json:"ownerNode,omitempty"`
	ClaimGeneration int64     `json:"claimGeneration"`
	Attempts        int       `json:"attempts"`
	MaxAttempts     int       `json:"maxAttempts"`
	LeaseUntil      time.Time `json:"leaseUntil,omitempty"`
	LastError       string    `json:"lastError,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type ServiceTemplate struct {
	ID              string         `json:"id"`
	WorkspaceID     string         `json:"workspaceId"`
	ProjectID       string         `json:"projectId"`
	Name            string         `json:"name"`
	Version         int            `json:"version"`
	DeployerType    string         `json:"deployerType"`
	ParametersJSON  string         `json:"parametersJson"`
	Defaults        map[string]any `json:"defaults"`
	ProtectedFields []string       `json:"protectedFields,omitempty"`
	TemplateBody    string         `json:"templateBody"`
	Digest          string         `json:"digest"`
	CreatedBy       string         `json:"createdBy"`
	CreatedAt       time.Time      `json:"createdAt"`
}

type PolicyRule struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Subject     string `json:"subject"` // role or principal id
	ProjectID   string `json:"projectId"` // * or id
	TargetID    string `json:"targetId"`  // * or id
	Action      string `json:"action"`    // * or action
	Effect      string `json:"effect"`    // allow | deny
}

type Session struct {
	TokenHash   string
	PrincipalID string
	WorkspaceID string
	Roles       []string
	IsAdmin     bool
	Source      string
	ExpiresAt   time.Time
	Revoked     bool
	CreatedAt   time.Time
}

type ExternalEventRecord struct {
	Provider    string
	Org         string
	EventID     string
	PayloadHash string
	ProcessedAt time.Time
}

type NodeCapability struct {
	NodeID      string    `json:"nodeId"`
	Roles       []string  `json:"roles"`
	NetworkZone string    `json:"networkZone"`
	ConfigEpoch int       `json:"configEpoch"`
	Plugins     []string  `json:"plugins"`
	Versions    map[string]string `json:"versions"`
	Healthy     bool      `json:"healthy"`
	HeartbeatAt time.Time `json:"heartbeatAt"`
}

type ScheduleRecord struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspaceId"`
	PlanID       string    `json:"planId"`
	PlanDigest   string    `json:"planDigest"`
	Generation   int       `json:"generation"`
	ScheduledAt  time.Time `json:"scheduledAt"`
	Timezone     string    `json:"timezone"`
	Status       string    `json:"status"` // pending | triggered | cancelled
	ReleaseID    string    `json:"releaseId,omitempty"`
}

type ClusterConfigState struct {
	DesiredEpoch    int      `json:"desiredEpoch"`
	EffectiveEpoch  int      `json:"effectiveEpoch"`
	DisabledPlugins []string `json:"disabledPlugins"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// Repository and specialized plugin port interfaces.

type SecretStore interface {
	Resolve(ctx context.Context, ref string) (string, error)
}

type AuditWriter interface {
	Record(ctx context.Context, evt AuditEvent) error
	List(ctx context.Context, filter AuditFilter) ([]AuditEvent, error)
}

type AuditFilter struct {
	WorkspaceID string
	ProjectID   string
	TargetID    string
	ChangeID    string
	Limit       int
}

type MaterialProvider interface {
	TypeID() string
	DisplayName() string
	Family() string
	SchemaVersion() int
	SchemaJSON() string
	UIHintsJSON() string
	UIComponent() string
	Actions() []string
	ValidateMetadata(ctx context.Context, meta map[string]any) error
	CheckCompatibility(ctx context.Context, version MaterialVersion, target Target) error
	IsReversible() bool
}

type DeployRequest struct {
	ReleaseID       string
	Target          Target
	TargetPlan      TargetPlan
	OperationID     string
	IsRollback      bool
	InjectFailure   string // sandbox only: "", "health", "missing_metrics", "unknown", "crash_after_accept"
}

type DeployResult struct {
	OperationID    string
	ExternalRunID  string
	Status         string // succeeded | failed | unknown | paused
	HealthStatus   string // healthy | unhealthy | missing_metrics | unknown
	ActualVersions map[string]string
	Evidence       string
	ExecutionLabel string
	ErrMessage     string
}

type Deployer interface {
	ID() string
	Capabilities() []string
	IsSandbox() bool
	Render(ctx context.Context, target Target, plan TargetPlan) (string, error)
	Diff(ctx context.Context, target Target, plan TargetPlan) (string, error)
	Preflight(ctx context.Context, target Target, plan TargetPlan) error
	Apply(ctx context.Context, req DeployRequest) (DeployResult, error)
	Observe(ctx context.Context, target Target, operationID string) (DeployResult, error)
	Rollback(ctx context.Context, req DeployRequest, previous map[string]string) (DeployResult, error)
}

type ApprovalRequest struct {
	WorkspaceID   string
	ProjectID     string
	PlanID        string
	PlanDigest    string
	PolicyVersion string
	ApplicantID   string
	Summary       string
	Targets       []string
}

type ApprovalProvider interface {
	ID() string
	IsAuthoritativeExternal() bool
	Create(ctx context.Context, req ApprovalRequest) (externalID string, deepLink string, err error)
	GetStatus(ctx context.Context, externalID string) (status ApprovalStatus, approverID string, reason string, err error)
	VerifyEvent(ctx context.Context, headers map[string]string, body []byte) (eventID string, externalID string, status ApprovalStatus, approverID string, err error)
	Cancel(ctx context.Context, externalID string) error
}

type CIRunResult struct {
	RunID      string
	Status     string // pending | running | succeeded | failed | cancelled
	CommitSHA  string
	ImageRef   string
	Digest     string
	LogURL     string
	TestPassed bool
}

type CIProvider interface {
	ID() string
	Trigger(ctx context.Context, jobName string, params map[string]string) (runID string, err error)
	GetRun(ctx context.Context, jobName, runID string) (CIRunResult, error)
	Cancel(ctx context.Context, jobName, runID string) error
	VerifyWebhook(ctx context.Context, headers map[string]string, body []byte) (eventID string, result CIRunResult, err error)
}

type HealthEvaluation struct {
	Status     string // healthy | unhealthy | missing_metrics | stale | unauthorized | unavailable
	SampleRate float64
	Details    string
	CheckedAt  time.Time
}

type ObservabilityProvider interface {
	ID() string
	BuildDashboardLink(serviceID, targetID string, from, to time.Time) string
	BuildLogsLink(serviceID, targetID string, from, to time.Time) string
	QueryHealth(ctx context.Context, target Target, window time.Duration) (HealthEvaluation, error)
}

type DataSourceProvider interface {
	ID() string
	Engine() string
	Introspect(ctx context.Context, dsnRef string) ([]string, error)
	ReviewSQL(ctx context.Context, sql string) (risk string, reversible bool, err error)
}

type JobExecutor interface {
	ID() string
	Execute(ctx context.Context, operationID string, target Target, command string, args map[string]string) (DeployResult, error)
	Inspect(ctx context.Context, operationID string, target Target) (DeployResult, error)
}

// Store is the unified persistence port implemented identically by SQLite and PostgreSQL.
type Store interface {
	Driver() string
	Close() error
	Ping(ctx context.Context) error
	Migrate(ctx context.Context) error
	CheckSchemaCompatibility(ctx context.Context) error

	// Workspaces / Projects / Catalog
	EnsureWorkspace(ctx context.Context, ws Workspace) error
	GetWorkspace(ctx context.Context, id string) (Workspace, error)
	CreateProject(ctx context.Context, p Project) error
	ListProjects(ctx context.Context, workspaceID string) ([]Project, error)
	CreateService(ctx context.Context, s Service) error
	GetService(ctx context.Context, workspaceID, id string) (Service, error)
	ListServices(ctx context.Context, workspaceID string) ([]Service, error)
	CreateUnit(ctx context.Context, u DeploymentUnit) error
	ListUnits(ctx context.Context, workspaceID, serviceID string) ([]DeploymentUnit, error)
	CreateTarget(ctx context.Context, t Target) error
	GetTarget(ctx context.Context, workspaceID, id string) (Target, error)
	ListTargets(ctx context.Context, workspaceID string) ([]Target, error)
	UpdateTarget(ctx context.Context, t Target, expectedRevision int) error

	// Auth / Sessions / Policies
	CreateSession(ctx context.Context, s Session) error
	GetSession(ctx context.Context, tokenHash string) (Session, error)
	RevokeSession(ctx context.Context, tokenHash string) error
	RevokePrincipalSessions(ctx context.Context, workspaceID, principalID string) error
	AddPolicyRule(ctx context.Context, r PolicyRule) error
	ListPolicyRules(ctx context.Context, workspaceID string) ([]PolicyRule, error)
	DeletePolicyRule(ctx context.Context, workspaceID, id string) error

	// Materials & Schemas
	UpsertMaterialType(ctx context.Context, mt MaterialType) error
	ListMaterialTypes(ctx context.Context) ([]MaterialType, error)
	GetMaterialType(ctx context.Context, id string) (MaterialType, error)
	CreateMaterialSchema(ctx context.Context, ms MaterialSchema) error
	GetMaterialSchema(ctx context.Context, typeID string, version int) (MaterialSchema, error)
	CreateMaterial(ctx context.Context, m Material) error
	GetMaterial(ctx context.Context, workspaceID, id string) (Material, error)
	ListMaterials(ctx context.Context, workspaceID string) ([]Material, error)
	UpdateMaterialStatus(ctx context.Context, workspaceID, id, status string) error
	CreateMaterialVersion(ctx context.Context, mv MaterialVersion) error
	GetMaterialVersion(ctx context.Context, workspaceID, materialID, versionID string) (MaterialVersion, error)
	FindMaterialVersionByID(ctx context.Context, workspaceID, versionID string) (MaterialVersion, error)
	ListMaterialVersions(ctx context.Context, workspaceID, materialID string) ([]MaterialVersion, error)
	UpdateMaterialVersionStatus(ctx context.Context, workspaceID, materialID, versionID, status string) error
	DeleteMaterialVersion(ctx context.Context, workspaceID, materialID, versionID string) error
	CountMaterialVersionReferences(ctx context.Context, workspaceID, versionID string) (int, error)

	// Templates & Bundles
	CreateTemplate(ctx context.Context, tpl ServiceTemplate) error
	GetTemplate(ctx context.Context, workspaceID, id string, version int) (ServiceTemplate, error)
	ListTemplates(ctx context.Context, workspaceID string) ([]ServiceTemplate, error)
	CreateBundle(ctx context.Context, b MaterialBundle) error
	GetBundle(ctx context.Context, workspaceID, id string, revision int) (MaterialBundle, error)
	ListBundles(ctx context.Context, workspaceID string) ([]MaterialBundle, error)

	// Release Plans, Releases, Events & Approvals
	CreateReleasePlan(ctx context.Context, p ReleasePlan) error
	GetReleasePlan(ctx context.Context, workspaceID, id string) (ReleasePlan, error)
	CreateRelease(ctx context.Context, r Release, targets []ReleaseTargetState) error
	GetRelease(ctx context.Context, workspaceID, id string) (Release, error)
	ListReleases(ctx context.Context, workspaceID string) ([]Release, error)
	UpdateReleaseStatus(ctx context.Context, workspaceID, id string, expectedVersion int, status ReleaseStatus, currentBatch int) error
	UpsertReleaseTarget(ctx context.Context, rt ReleaseTargetState) error
	ListReleaseTargets(ctx context.Context, releaseID string) ([]ReleaseTargetState, error)
	AppendReleaseEvent(ctx context.Context, releaseID, eventType, targetID, payload string) (ReleaseEvent, error)
	ListReleaseEvents(ctx context.Context, releaseID string, afterSeq int64, limit int) ([]ReleaseEvent, error)
	CreateApproval(ctx context.Context, a Approval) error
	GetApproval(ctx context.Context, workspaceID, id string) (Approval, error)
	GetApprovalByExternalID(ctx context.Context, provider, externalID string) (Approval, error)
	ListApprovals(ctx context.Context, workspaceID string) ([]Approval, error)
	UpdateApprovalStatus(ctx context.Context, workspaceID, id string, status ApprovalStatus, approverID, reason string) error

	// Jobs, Locks, Idempotency, External Events, Schedules, Cluster State
	EnqueueJob(ctx context.Context, j Job) error
	ClaimNextJob(ctx context.Context, nodeID string, plugins []string, networkZone string, leaseDur time.Duration) (Job, bool, error)
	RenewJobLease(ctx context.Context, jobID, nodeID string, generation int64, leaseDur time.Duration) (bool, error)
	CompleteJob(ctx context.Context, jobID, nodeID string, generation int64, status, lastError string) (bool, error)
	GetJob(ctx context.Context, id string) (Job, error)
	ListJobsByStatus(ctx context.Context, statuses []string) ([]Job, error)
	ListAllJobs(ctx context.Context, workspaceID string) ([]Job, error)
	AcquireResourceLock(ctx context.Context, resourceKey, ownerID string, ttl time.Duration) (bool, error)
	ReleaseResourceLock(ctx context.Context, resourceKey, ownerID string) error
	GetIdempotency(ctx context.Context, wsID, actorID, op, key string) (IdempotencyRecord, bool, error)
	SaveIdempotency(ctx context.Context, rec IdempotencyRecord) error
	RecordExternalEvent(ctx context.Context, rec ExternalEventRecord) (inserted bool, err error)
	CreateSchedule(ctx context.Context, s ScheduleRecord) (inserted bool, err error)
	ListDueSchedules(ctx context.Context, now time.Time) ([]ScheduleRecord, error)
	MarkScheduleTriggered(ctx context.Context, id, releaseID string) (bool, error)
	UpsertNodeCapability(ctx context.Context, nc NodeCapability) error
	ListNodeCapabilities(ctx context.Context) ([]NodeCapability, error)
	GetClusterConfigState(ctx context.Context) (ClusterConfigState, error)
	UpdateClusterConfigState(ctx context.Context, st ClusterConfigState) error

	// Audit
	RecordAudit(ctx context.Context, evt AuditEvent) error
	ListAudit(ctx context.Context, filter AuditFilter) ([]AuditEvent, error)
	SetRecoveryMode(ctx context.Context, enabled bool) error
	IsRecoveryMode(ctx context.Context) (bool, error)
}
