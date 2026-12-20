package ports

import (
	"context"
	"time"
)

// --- P1 Domain Objects (OPS, DB, Access/IAM, Gateway, Builtin CI, Release Extensions, Global Search) ---

type Host struct {
	ID          string            `json:"id"`
	WorkspaceID string            `json:"workspaceId"`
	ProjectID   string            `json:"projectId"`
	Name        string            `json:"name"`
	Address     string            `json:"address"`
	SSHPort     int               `json:"sshPort"`
	NetworkZone string            `json:"networkZone"`
	OS          string            `json:"os"`
	Arch        string            `json:"arch"`
	Labels      map[string]string `json:"labels,omitempty"`
	Status      string            `json:"status"` // online | offline | draining
	CreatedAt   time.Time         `json:"createdAt"`
}

type JobTemplate struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspaceId"`
	ProjectID     string    `json:"projectId"`
	Name          string    `json:"name"`
	Version       int       `json:"version"`
	Executor      string    `json:"executor"` // job.shell | job.python
	ScriptBody    string    `json:"scriptBody"`
	TimeoutSec    int       `json:"timeoutSec"`
	Idempotent    bool      `json:"idempotent"`
	Digest        string    `json:"digest"`
	CreatedBy     string    `json:"createdBy"`
	CreatedAt     time.Time `json:"createdAt"`
}

type JobRun struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspaceId"`
	ProjectID       string    `json:"projectId"`
	TemplateID      string    `json:"templateId"`
	TemplateVersion int       `json:"templateVersion"`
	OperationID     string    `json:"operationId"`
	TargetHosts     []string  `json:"targetHosts"`
	ParamsJSON      string    `json:"paramsJson"`
	Status          string    `json:"status"` // pending | running | succeeded | failed | unknown
	OutputSummary   string    `json:"outputSummary"`
	ActorID         string    `json:"actorId"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type DataSource struct {
	ID              string   `json:"id"`
	WorkspaceID     string   `json:"workspaceId"`
	ProjectID       string   `json:"projectId"`
	Name            string   `json:"name"`
	Engine          string   `json:"engine"` // sqlite | postgres | mysql
	DSNRef          string   `json:"dsnRef"` // env: or file: ONLY
	ReadOnlyAllowed bool     `json:"readOnlyAllowed"`
	AllowedTables   []string `json:"allowedTables,omitempty"`
	SensitiveCols   []string `json:"sensitiveCols,omitempty"`
	Environment     string   `json:"environment"`
	CreatedAt       time.Time `json:"createdAt"`
}

type SQLTicket struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspaceId"`
	ProjectID     string    `json:"projectId"`
	DataSourceID  string    `json:"dataSourceId"`
	SQLText       string    `json:"sqlText"`
	RiskLevel     string    `json:"riskLevel"` // low | medium | high | critical
	Reversible    bool      `json:"reversible"`
	ApprovalID    string    `json:"approvalId,omitempty"`
	Status        string    `json:"status"` // pending_approval | approved | executed | failed | rejected
	AffectedRows  int64     `json:"affectedRows"`
	ExecutionNote string    `json:"executionNote,omitempty"`
	ApplicantID   string    `json:"applicantId"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type SQLQueryResult struct {
	Columns     []string         `json:"columns"`
	Rows        []map[string]any `json:"rows"`
	RowCount    int              `json:"rowCount"`
	MaskedCols  []string         `json:"maskedCols,omitempty"`
	Truncated   bool             `json:"truncated"`
}

type TempGrant struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspaceId"`
	ProjectID    string    `json:"projectId"`
	PrincipalID  string    `json:"principalId"`
	TargetID     string    `json:"targetId"`
	Action       string    `json:"action"`
	Reason       string    `json:"reason"`
	IsEmergency  bool      `json:"isEmergency"` // break-glass (IAM-10)
	ReviewNeeded bool      `json:"reviewNeeded"`
	PolicyRuleID string    `json:"policyRuleId"`
	Status       string    `json:"status"` // active | expired | revoked
	ExpiresAt    time.Time `json:"expiresAt"`
	GrantedBy    string    `json:"grantedBy"`
	CreatedAt    time.Time `json:"createdAt"`
}

type GatewayDomain struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspaceId"`
	ProjectID     string    `json:"projectId"`
	Domain        string    `json:"domain"`
	TLSMode       string    `json:"tlsMode"` // acme | managed | passthrough
	CertExpiresAt time.Time `json:"certExpiresAt"`
	DNSProvider   string    `json:"dnsProvider,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

type GatewayRoute struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspaceId"`
	ProjectID    string    `json:"projectId"`
	DomainID     string    `json:"domainId"`
	PathPrefix   string    `json:"pathPrefix"`
	UpstreamSvc  string    `json:"upstreamSvc"`
	CanaryWeight int       `json:"canaryWeight"`
	CanarySvc    string    `json:"canarySvc,omitempty"`
	Status       string    `json:"status"` // active | draft
	UpdatedAt    time.Time `json:"updatedAt"`
}

type CIPipeline struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspaceId"`
	ProjectID    string    `json:"projectId"`
	Name         string    `json:"name"`
	RepoURL      string    `json:"repoUrl"`
	BuildCommand string    `json:"buildCommand"`
	OutputType   string    `json:"outputType"` // artifact.oci | artifact.binary
	RetentionMax int       `json:"retentionMax"`
	CreatedAt    time.Time `json:"createdAt"`
}

type CIRun struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspaceId"`
	PipelineID     string    `json:"pipelineId"`
	CommitSHA      string    `json:"commitSha"`
	Status         string    `json:"status"` // running | succeeded | failed
	ArtifactDigest string    `json:"artifactDigest,omitempty"`
	SBOMVerified   bool      `json:"sbomVerified"`
	LogSummary     string    `json:"logSummary,omitempty"`
	TriggeredBy    string    `json:"triggeredBy"`
	CreatedAt      time.Time `json:"createdAt"`
}

type ChangeWindow struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"` // freeze | maintenance
	Environment string    `json:"environment"`
	StartsAt    time.Time `json:"startsAt"`
	EndsAt      time.Time `json:"endsAt"`
	Reason      string    `json:"reason"`
}

type DriftCheck struct {
	TargetID        string            `json:"targetId"`
	Drifted         bool              `json:"drifted"`
	ExpectedBinding map[string]string `json:"expectedBinding"`
	ActualBinding   map[string]string `json:"actualBinding"`
	CheckedAt       time.Time         `json:"checkedAt"`
}

type SearchResult struct {
	Kind        string `json:"kind"` // service | target | material | host | datasource | route
	ID          string `json:"id"`
	Name        string `json:"name"`
	ProjectID   string `json:"projectId"`
	Environment string `json:"environment,omitempty"`
}

// P1Store extends persistence for P1 optional business modules (implemented by both SQLite & PostgreSQL).
type P1Store interface {
	CreateHost(ctx context.Context, h Host) error
	ListHosts(ctx context.Context, workspaceID string) ([]Host, error)
	CreateJobTemplate(ctx context.Context, jt JobTemplate) error
	GetJobTemplate(ctx context.Context, workspaceID, id string, version int) (JobTemplate, error)
	ListJobTemplates(ctx context.Context, workspaceID string) ([]JobTemplate, error)
	CreateJobRun(ctx context.Context, jr JobRun) error
	UpdateJobRun(ctx context.Context, workspaceID, id, status, output string) error
	ListJobRuns(ctx context.Context, workspaceID string) ([]JobRun, error)

	CreateDataSource(ctx context.Context, ds DataSource) error
	GetDataSource(ctx context.Context, workspaceID, id string) (DataSource, error)
	ListDataSources(ctx context.Context, workspaceID string) ([]DataSource, error)
	CreateSQLTicket(ctx context.Context, t SQLTicket) error
	GetSQLTicket(ctx context.Context, workspaceID, id string) (SQLTicket, error)
	UpdateSQLTicket(ctx context.Context, workspaceID, id, status string, affected int64, note string) error
	ListSQLTickets(ctx context.Context, workspaceID string) ([]SQLTicket, error)

	CreateTempGrant(ctx context.Context, g TempGrant) error
	ListTempGrants(ctx context.Context, workspaceID string) ([]TempGrant, error)
	UpdateTempGrantStatus(ctx context.Context, workspaceID, id, status string) error

	CreateGatewayDomain(ctx context.Context, d GatewayDomain) error
	ListGatewayDomains(ctx context.Context, workspaceID string) ([]GatewayDomain, error)
	CreateGatewayRoute(ctx context.Context, r GatewayRoute) error
	ListGatewayRoutes(ctx context.Context, workspaceID string) ([]GatewayRoute, error)

	CreateCIPipeline(ctx context.Context, p CIPipeline) error
	ListCIPipelines(ctx context.Context, workspaceID string) ([]CIPipeline, error)
	CreateCIRun(ctx context.Context, r CIRun) error
	ListCIRuns(ctx context.Context, workspaceID, pipelineID string) ([]CIRun, error)

	CreateChangeWindow(ctx context.Context, cw ChangeWindow) error
	ListChangeWindows(ctx context.Context, workspaceID string) ([]ChangeWindow, error)
}

// SQLDriverExecutor is implemented by datasource plugins (sqlite/postgres) so internal/modules/database never imports database/sql.
type SQLDriverExecutor interface {
	Engine() string
	QueryReadOnly(ctx context.Context, dsn, query string, maxRows int) (columns []string, rows []map[string]any, truncated bool, err error)
	ExecChange(ctx context.Context, dsn, sqlText string) (affectedRows int64, err error)
}
