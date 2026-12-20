package ports

import (
	"context"
	"time"
)

// --- P2 Domain Objects (DORA, Release Trains, Multi-Arch, Redis, Cloud Cost/MinIO, Feature Flags, API Consumers, Runbooks) ---

type DORAReport struct {
	WorkspaceID        string                 `json:"workspaceId"`
	Environment        string                 `json:"environment"`
	TotalReleases      int                    `json:"totalReleases"` // unique releases; retries never inflate denominator (REL-12)
	SucceededReleases  int                    `json:"succeededReleases"`
	FailedOrRolledBack int                    `json:"failedOrRolledBack"`
	ChangeFailureRate  float64                `json:"changeFailureRate"`
	AvgMTTRSeconds     float64                `json:"avgMttrSeconds"`
	AvgApprovalWaitSec float64                `json:"avgApprovalWaitSec"`
	ByEnvironment      map[string]DORAEnvStat `json:"byEnvironment"`
	GeneratedAt        time.Time              `json:"generatedAt"`
}

type DORAEnvStat struct {
	Total     int     `json:"total"`
	Succeeded int     `json:"succeeded"`
	Failed    int     `json:"failed"`
	CFR       float64 `json:"cfr"`
}

type ReleaseTrain struct {
	ID          string            `json:"id"`
	WorkspaceID string            `json:"workspaceId"`
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Services    map[string]string `json:"services"` // serviceId -> pinned version/digest
	Status      string            `json:"status"`   // draft | frozen | released
	CreatedBy   string            `json:"createdBy"`
	CreatedAt   time.Time         `json:"createdAt"`
}

type MultiArchCheck struct {
	TargetID      string   `json:"targetId"`
	TargetOS      string   `json:"targetOs"`
	TargetArch    string   `json:"targetArch"`
	ArtifactArchs []string `json:"artifactArchs"`
	Compatible    bool     `json:"compatible"`
	Reason        string   `json:"reason"`
}

type RedisSource struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspaceId"`
	ProjectID       string    `json:"projectId"`
	Name            string    `json:"name"`
	AddrRef         string    `json:"addrRef"` // env: or file: ONLY
	AllowedCommands []string  `json:"allowedCommands"`
	AllowedPrefixes []string  `json:"allowedPrefixes"`
	Environment     string    `json:"environment"`
	CreatedAt       time.Time `json:"createdAt"`
}

type RedisExecResult struct {
	SourceID string `json:"sourceId"`
	Command  string `json:"command"`
	Key      string `json:"key,omitempty"`
	Result   string `json:"result"`
}

// RedisExecutor is implemented by plugins/datasource/redis_ds so internal/modules/insights stays network-agnostic.
type RedisExecutor interface {
	ID() string
	ExecCommand(ctx context.Context, addr, cmd string, args ...string) (string, error)
}

type CloudAccount struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Provider    string    `json:"provider"` // aliyun | aws | gcp | minio
	Name        string    `json:"name"`
	Region      string    `json:"region"`
	CredRef     string    `json:"credRef"` // env: or file: ONLY
	ReadOnly    bool      `json:"readOnly"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
}

type CloudAsset struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspaceId"`
	ProjectID      string    `json:"projectId"`
	AccountID      string    `json:"accountId"`
	Kind           string    `json:"kind"` // vm | bucket | eip | db | disk
	Name           string    `json:"name"`
	Region         string    `json:"region"`
	MonthlyCostUSD float64   `json:"monthlyCostUsd"`
	IdleDays       int       `json:"idleDays"`
	PublicExposed  bool      `json:"publicExposed"`
	Owner          string    `json:"owner"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type CostAllocationReport struct {
	WorkspaceID       string             `json:"workspaceId"`
	TotalMonthlyUSD   float64            `json:"totalMonthlyUsd"`
	AllocatedByProj   map[string]float64 `json:"allocatedByProject"`
	UnallocatedUSD    float64            `json:"unallocatedUsd"`
	IdleAssets        []CloudAsset       `json:"idleAssets"`
	PublicExposedList []CloudAsset       `json:"publicExposedAssets"`
}

type FeatureFlag struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspaceId"`
	ProjectID     string    `json:"projectId"`
	Key           string    `json:"key"`
	Enabled       bool      `json:"enabled"`
	RolloutPct    int       `json:"rolloutPct"`
	TargetTenants []string  `json:"targetTenants,omitempty"`
	Owner         string    `json:"owner"`
	ExpiresAt     time.Time `json:"expiresAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type APIConsumer struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	ProjectID   string    `json:"projectId"`
	Name        string    `json:"name"`
	KeyHash     string    `json:"keyHash"`
	Scopes      []string  `json:"scopes"`
	QuotaPerMin int       `json:"quotaPerMin"`
	Status      string    `json:"status"` // active | revoked
	CreatedAt   time.Time `json:"createdAt"`
}

type Runbook struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	ServiceID   string    `json:"serviceId"`
	Title       string    `json:"title"`
	Version     int       `json:"version"`
	StepsMD     string    `json:"stepsMd"`
	Owner       string    `json:"owner"`
	ReviewDueAt time.Time `json:"reviewDueAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type CreateAPIConsumerResult struct {
	Consumer APIConsumer `json:"consumer"`
	PlainKey string      `json:"plainKey"` // returned ONCE on creation; only SHA-256 hash is persisted (GW-07)
}

type PolicySimulationCandidate struct {
	PrincipalID string   `json:"principalId"`
	Roles       []string `json:"roles"`
}

type PolicySimulationRequest struct {
	Action      string                      `json:"action"`
	Environment string                      `json:"environment,omitempty"`
	TargetRoles []string                    `json:"targetRoles"`
	Effect      string                      `json:"effect"` // allow | deny
	Candidates  []PolicySimulationCandidate `json:"candidates"`
}

type PolicySimulationResult struct {
	Action             string   `json:"action"`
	Environment        string   `json:"environment"`
	Effect             string   `json:"effect"`
	ImpactedPrincipals []string `json:"impactedPrincipals"`
	NewlyDenied        []string `json:"newlyDenied"`
	NewlyAllowed       []string `json:"newlyAllowed"`
	Unchanged          []string `json:"unchanged"`
	Mutated            bool     `json:"mutated"` // always false for dry-run simulation (IAM-13)
}

// ObjectStorageClient is implemented by plugins/cloud/s3_store for real MinIO/S3 operations (CLD-06).
type ObjectStorageClient interface {
	ID() string
	ListBuckets(ctx context.Context, endpoint, accessKey, secretKey string) ([]string, error)
	PutObject(ctx context.Context, endpoint, accessKey, secretKey, bucket, key string, body []byte) error
	GetObject(ctx context.Context, endpoint, accessKey, secretKey, bucket, key string) ([]byte, error)
	CreateBucket(ctx context.Context, endpoint, accessKey, secretKey, bucket string) error
}

// P2Store persists P2 entities identically on SQLite and PostgreSQL 16.
type P2Store interface {
	CreateReleaseTrain(ctx context.Context, rt ReleaseTrain) error
	ListReleaseTrains(ctx context.Context, workspaceID string) ([]ReleaseTrain, error)

	CreateRedisSource(ctx context.Context, rs RedisSource) error
	GetRedisSource(ctx context.Context, workspaceID, id string) (RedisSource, error)
	ListRedisSources(ctx context.Context, workspaceID string) ([]RedisSource, error)

	CreateCloudAccount(ctx context.Context, a CloudAccount) error
	ListCloudAccounts(ctx context.Context, workspaceID string) ([]CloudAccount, error)
	UpsertCloudAsset(ctx context.Context, a CloudAsset) error
	ListCloudAssets(ctx context.Context, workspaceID string) ([]CloudAsset, error)

	UpsertFeatureFlag(ctx context.Context, f FeatureFlag) error
	ListFeatureFlags(ctx context.Context, workspaceID string) ([]FeatureFlag, error)

	CreateAPIConsumer(ctx context.Context, c APIConsumer) error
	ListAPIConsumers(ctx context.Context, workspaceID string) ([]APIConsumer, error)
	RevokeAPIConsumer(ctx context.Context, workspaceID, id string) error

	UpsertRunbook(ctx context.Context, rb Runbook) error
	ListRunbooks(ctx context.Context, workspaceID string) ([]Runbook, error)
}
