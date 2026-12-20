package ports

import (
	"context"
	"time"
)

// --- v0.10.0 Visual RBAC Role Matrix & Controlled Audited Console ---

type RBACRole struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Actions     []string  `json:"actions"`
	Builtin     bool      `json:"builtin"`
	CreatedAt   time.Time `json:"createdAt"`
}

type RBACBinding struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Subject     string    `json:"subject"`
	RoleID      string    `json:"roleId"`
	ProjectID   string    `json:"projectId"`
	TargetID    string    `json:"targetId"`
	Effect      string    `json:"effect"` // allow | deny
	CreatedBy   string    `json:"createdBy"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ConsoleSession struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspaceId"`
	TargetID    string     `json:"targetId"`
	ActorID     string     `json:"actorId"`
	Reason      string     `json:"reason"`
	Status      string     `json:"status"` // active | closed
	CreatedAt   time.Time  `json:"createdAt"`
	ClosedAt    *time.Time `json:"closedAt,omitempty"`
}

type ConsoleTranscriptEntry struct {
	ID        string    `json:"id"`
	SessionID string    `json:"sessionId"`
	Seq       int       `json:"seq"`
	ActorID   string    `json:"actorId"`
	Command   string    `json:"command"`
	Outcome   string    `json:"outcome"` // executed | blocked
	Output    string    `json:"output"`
	CreatedAt time.Time `json:"createdAt"`
}

type RbacConsoleStore interface {
	UpsertRBACRole(ctx context.Context, role RBACRole) error
	ListRBACRoles(ctx context.Context, workspaceID string) ([]RBACRole, error)
	CreateRBACBinding(ctx context.Context, b RBACBinding) error
	ListRBACBindings(ctx context.Context, workspaceID string) ([]RBACBinding, error)
	DeleteRBACBinding(ctx context.Context, workspaceID, id string) error

	CreateConsoleSession(ctx context.Context, sess ConsoleSession) error
	GetConsoleSession(ctx context.Context, workspaceID, id string) (ConsoleSession, error)
	ListConsoleSessions(ctx context.Context, workspaceID string) ([]ConsoleSession, error)
	AppendConsoleTranscript(ctx context.Context, entry ConsoleTranscriptEntry) error
	ListConsoleTranscripts(ctx context.Context, sessionID string) ([]ConsoleTranscriptEntry, error)
}
