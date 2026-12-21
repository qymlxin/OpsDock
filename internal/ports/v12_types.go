package ports

import (
	"context"
	"time"
)

// --- v1.2.0 Governance Hooks, Resource Quotas, GPU Compute Ops, K8s Inspector & Live Executor Ports ---

// ReleaseGateInput carries the release context evaluated by pluggable governance hooks (freeze windows, SLO, approvals, HPA, quotas).
type ReleaseGateInput struct {
	Stage         string       // plan | submit | execute | schedule | resume
	WorkspaceID   string       `json:"workspaceId"`
	ProjectID     string       `json:"projectId"`
	ServiceID     string       `json:"serviceId"`
	ServiceTier   string       `json:"serviceTier,omitempty"`
	PrincipalID   string       `json:"principalId"`
	PrincipalRole []string     `json:"principalRoles,omitempty"`
	IsAdmin       bool         `json:"isAdmin"`
	Plan          ReleasePlan  `json:"plan"`
	Targets       []Target     `json:"targets"`
	Now           time.Time    `json:"now"`
}

// ReleaseGateDecision summarizes policy outcomes from a ReleaseGovernanceHook.
type ReleaseGateDecision struct {
	Allowed           bool     `json:"allowed"`
	DenyCode          string   `json:"denyCode,omitempty"`
	DenyReason        string   `json:"denyReason,omitempty"`
	RequireApproval   bool     `json:"requireApproval,omitempty"`
	RequiredApprovals int      `json:"requiredApprovals,omitempty"`
	ApproverRoles     []string `json:"approverRoles,omitempty"`
	PolicyID          string   `json:"policyId,omitempty"`
	Warnings          []string `json:"warnings,omitempty"`
}

// ReleaseGovernanceHook lets external governance modules (CI freeze windows, ecosystem SLO budgets,
// governance approval policies, HPA guards, quota enforcement) plug into releases without lateral imports.
type ReleaseGovernanceHook interface {
	Name() string
	EvaluateReleaseGate(ctx context.Context, in ReleaseGateInput) (ReleaseGateDecision, error)
}

// TempGrantReaperStore lets the scheduler reclaim expired temporary grants across all workspaces.
type TempGrantReaperStore interface {
	ListActiveTempGrants(ctx context.Context) ([]TempGrant, error)
}

// --- Resource Quotas (quota plugin) ---

type ResourceQuota struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	ScopeType   string    `json:"scopeType"` // workspace | project | principal
	ScopeID     string    `json:"scopeId"`
	Resource    string    `json:"resource"` // targets | users | concurrent_jobs | concurrent_releases | release_blast_radius
	LimitValue  int64     `json:"limitValue"`
	Reason      string    `json:"reason,omitempty"`
	UpdatedBy   string    `json:"updatedBy"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type QuotaCheckRequest struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId,omitempty"`
	PrincipalID string `json:"principalId,omitempty"`
	Resource    string `json:"resource"` // targets | users | concurrent_jobs | concurrent_releases | release_blast_radius
	Requested   int64  `json:"requested"`
}

type QuotaStatus struct {
	ScopeType string `json:"scopeType"`
	ScopeID   string `json:"scopeId"`
	Resource  string `json:"resource"`
	Used      int64  `json:"used"`
	Limit     int64  `json:"limit"`
	Exceeded  bool   `json:"exceeded"`
}

// QuotaEnforcer enforces workspace/project/principal ceilings and returns kernel.ErrCodeQuotaExceeded (422) on breach.
type QuotaEnforcer interface {
	CheckQuota(ctx context.Context, req QuotaCheckRequest) error
	WorkspaceQuotaSummary(ctx context.Context, workspaceID string) ([]QuotaStatus, error)
}

type QuotaStore interface {
	UpsertResourceQuota(ctx context.Context, q ResourceQuota) error
	ListResourceQuotas(ctx context.Context, workspaceID string) ([]ResourceQuota, error)
	DeleteResourceQuota(ctx context.Context, workspaceID, id string) error
	CountTargetsInWorkspace(ctx context.Context, workspaceID string) (int64, error)
	CountUsersInWorkspace(ctx context.Context, workspaceID string) (int64, error)
	CountActiveJobRuns(ctx context.Context, workspaceID, projectID, principalID string) (int64, error)
	CountActiveReleases(ctx context.Context, workspaceID, projectID, principalID string) (int64, error)
}

// --- GPU Compute Ops Plugin Family (gpu.inventory / gpu.quota / gpu.telemetry) ---

type GPUDevice struct {
	ID              string            `json:"id"`
	WorkspaceID     string            `json:"workspaceId"`
	NodeName        string            `json:"nodeName"`
	UUID            string            `json:"uuid"`
	Model           string            `json:"model"`
	VRAMMiB         int64             `json:"vramMiB"`
	CUDAVersion     string            `json:"cudaVersion"`
	MIGProfile      string            `json:"migProfile,omitempty"`
	CollectorSource string            `json:"collectorSource"` // sandbox | ssh-nvidia-smi | dcgm-http | k8s-labels
	HealthStatus    string            `json:"healthStatus"`    // healthy | degraded | faulty
	Cordoned        bool              `json:"cordoned"`
	CordonReason    string            `json:"cordonReason,omitempty"`
	Labels          map[string]string `json:"labels,omitempty"`
	UpdatedAt       time.Time         `json:"updatedAt"`
}

type GPUQuota struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspaceId"`
	ScopeType    string    `json:"scopeType"` // workspace | project
	ScopeID      string    `json:"scopeId"`
	MaxCards     int       `json:"maxCards"`
	MaxVRAMMiB   int64     `json:"maxVramMiB"`
	MaxMIGSlices int       `json:"maxMigSlices"`
	UpdatedBy    string    `json:"updatedBy"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type GPULease struct {
	ID                  string    `json:"id"`
	WorkspaceID         string    `json:"workspaceId"`
	ProjectID           string    `json:"projectId"`
	PrincipalID         string    `json:"principalId"`
	DeviceIDs           []string  `json:"deviceIds"`
	Cards               int       `json:"cards"`
	VRAMMiB             int64     `json:"vramMiB"`
	MIGProfile          string    `json:"migProfile,omitempty"`
	MIGSlices           int       `json:"migSlices"`
	Priority            int       `json:"priority"`
	PreemptionProtected bool      `json:"preemptionProtected"`
	Status              string    `json:"status"` // active | released | expired | preempted
	Reason              string    `json:"reason,omitempty"`
	ExpiresAt           time.Time `json:"expiresAt"`
	CreatedAt           time.Time `json:"createdAt"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

type GPUTelemetrySample struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspaceId"`
	DeviceUUID     string    `json:"deviceUuid"`
	NodeName       string    `json:"nodeName"`
	UtilizationPct float64   `json:"utilizationPct"`
	MemoryUsedMiB  int64     `json:"memoryUsedMiB"`
	MemoryTotalMiB int64     `json:"memoryTotalMiB"`
	TemperatureC   float64   `json:"temperatureC"`
	ECCSBE         int64     `json:"eccSbe"`
	ECCDBE         int64     `json:"eccDbe"`
	XIDCode        int       `json:"xidCode"`
	SampledAt      time.Time `json:"sampledAt"`
}

type GPUFinOpsRecommendation struct {
	DeviceUUID     string  `json:"deviceUuid"`
	NodeName       string  `json:"nodeName"`
	Model          string  `json:"model"`
	AvgUtilPct     float64 `json:"avgUtilPct"`
	SuggestionCode string  `json:"suggestionCode"` // idle_reclaim | fault_cordon | mig_partition
	MessageZh      string  `json:"messageZh"`
	MessageEn      string  `json:"messageEn"`
}

type GPUStore interface {
	UpsertGPUDevice(ctx context.Context, d GPUDevice) error
	ListGPUDevices(ctx context.Context, workspaceID string) ([]GPUDevice, error)
	SetGPUDeviceCordon(ctx context.Context, workspaceID, uuid string, cordoned bool, reason, healthStatus string) error

	UpsertGPUQuota(ctx context.Context, q GPUQuota) error
	ListGPUQuotas(ctx context.Context, workspaceID string) ([]GPUQuota, error)

	CreateGPULease(ctx context.Context, l GPULease) error
	GetGPULease(ctx context.Context, workspaceID, id string) (GPULease, error)
	ListGPULeases(ctx context.Context, workspaceID string) ([]GPULease, error)
	ListAllActiveGPULeases(ctx context.Context) ([]GPULease, error)
	UpdateGPULease(ctx context.Context, l GPULease) error

	RecordGPUTelemetry(ctx context.Context, s GPUTelemetrySample) error
	ListGPUTelemetry(ctx context.Context, workspaceID, deviceUUID string, limit int) ([]GPUTelemetrySample, error)
}

// --- Kubernetes Cluster Inspector Port (implemented strictly inside plugins/deploy/kubernetes/) ---

type K8sNodeGPUInfo struct {
	NodeName    string            `json:"nodeName"`
	GPUCount    int               `json:"gpuCount"`
	GPUModel    string            `json:"gpuModel"`
	VRAMMiB     int64             `json:"vramMiB"`
	CUDAVersion string            `json:"cudaVersion"`
	MIGProfile  string            `json:"migProfile,omitempty"`
	Healthy     bool              `json:"healthy"`
	Cordoned    bool              `json:"cordoned"`
	Labels      map[string]string `json:"labels,omitempty"`
}

type K8sEvictionResult struct {
	NodeName       string   `json:"nodeName"`
	Safe           bool     `json:"safe"`
	Cordoned       bool     `json:"cordoned"`
	EvictedPods    []string `json:"evictedPods,omitempty"`
	BlockedByPDB   []string `json:"blockedByPdb,omitempty"`
	LiveClusterRun bool     `json:"liveClusterRun"`
	Message        string   `json:"message"`
}

type K8sClusterInspector interface {
	ListGPUNodes(ctx context.Context, target Target) ([]K8sNodeGPUInfo, error)
	CordonAndEvictNode(ctx context.Context, target Target, nodeName string, dryRun bool) (K8sEvictionResult, error)
}

// --- Persistent Job Idempotency & Pluggable External Adapters ---

type JobIdempotencyRecord struct {
	IdempotencyKey string    `json:"idempotencyKey"`
	ExecutorID     string    `json:"executorId"`
	TargetID       string    `json:"targetId"`
	Status         string    `json:"status"`
	ExitCode       int       `json:"exitCode"`
	Evidence       string    `json:"evidence"`
	ErrorMessage   string    `json:"errorMessage,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type JobIdempotencyStore interface {
	GetJobIdempotency(ctx context.Context, key string) (JobIdempotencyRecord, bool, error)
	SaveJobIdempotency(ctx context.Context, rec JobIdempotencyRecord) error
}

// ScheduledJobStoreExtension lets the scheduler loop query enabled jobs across all workspaces.
type ScheduledJobStoreExtension interface {
	ListAllScheduledJobs(ctx context.Context) ([]ScheduledJob, error)
}

// RemediationExecutor lets edgeauto execute real runbook/webhook/job remediations via pluggable adapters.
type RemediationExecutor interface {
	ExecuteRemediation(ctx context.Context, rule RemediationRule, alertSummary string) (evidence string, err error)
}

// CloudProvider lets cloudops discover real assets/costs from external cloud APIs via pluggable adapters.
type CloudProvider interface {
	Provider() string
	DiscoverAssets(ctx context.Context, acc CloudAccount, sec SecretStore) ([]CloudAsset, error)
}

// MQBrokerClient lets ecosystem inspect real Kafka/RabbitMQ brokers and replay DLQ messages via pluggable adapters.
type MQBrokerClient interface {
	Broker() string
	InspectTopics(ctx context.Context, brokerURL, authRef string, sec SecretStore) ([]MQTopic, error)
	ReplayDLQ(ctx context.Context, topic MQTopic, count int, sec SecretStore) (evidence string, err error)
}
