package ops

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/materials"
	"example.com/opsdock/internal/ports"
)

// Service implements P1 Host Inventory, Job Templates, and Controlled Batch Job Execution (OPS-01..06).
type Service struct {
	mu        sync.RWMutex
	store     ports.P1Store
	authz     kernel.Authorizer
	audit     ports.AuditWriter
	plugins   *kernel.Manager
	executors map[string]ports.JobExecutor
	quotas    ports.QuotaEnforcer
}

func (s *Service) SetQuotaEnforcer(q ports.QuotaEnforcer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quotas = q
}

func NewService(store ports.P1Store, authz kernel.Authorizer, audit ports.AuditWriter, plugins *kernel.Manager) *Service {
	return &Service{
		store:     store,
		authz:     authz,
		audit:     audit,
		plugins:   plugins,
		executors: make(map[string]ports.JobExecutor),
	}
}

func (s *Service) RegisterExecutor(ex ports.JobExecutor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.executors[ex.ID()] = ex
}

func (s *Service) Executor(id string) (ports.JobExecutor, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ex, ok := s.executors[id]
	return ex, ok
}

func (s *Service) CreateHost(ctx context.Context, p kernel.Principal, h ports.Host) (ports.Host, error) {
	if h.WorkspaceID == "" {
		h.WorkspaceID = p.WorkspaceID
	}
	if h.ProjectID == "" {
		h.ProjectID = "default"
	}
	if h.ID == "" {
		h.ID = "host-" + uuid.NewString()[:8]
	}
	if h.Name == "" {
		h.Name = h.ID
	}
	if h.Status == "" {
		h.Status = "online"
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: h.WorkspaceID, ProjectID: h.ProjectID, Action: "ops.host.write", Resource: "host", ResourceID: h.ID,
	}); err != nil {
		return ports.Host{}, err
	}
	h.CreatedAt = time.Now().UTC()
	if err := s.store.CreateHost(ctx, h); err != nil {
		return ports.Host{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: h.WorkspaceID, ProjectID: h.ProjectID, ActorID: p.ID,
		Action: "ops.host.create", Resource: "host", ResourceID: h.ID, Outcome: "ok",
	})
	return h, nil
}

func (s *Service) ListHosts(ctx context.Context, p kernel.Principal) ([]ports.Host, error) {
	all, err := s.store.ListHosts(ctx, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]ports.Host, 0, len(all))
	for _, h := range all {
		if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: h.ProjectID, Action: "ops.host.read", Resource: "host", ResourceID: h.ID,
		}); err == nil {
			out = append(out, h)
		}
	}
	return out, nil
}

func (s *Service) CreateJobTemplate(ctx context.Context, p kernel.Principal, jt ports.JobTemplate) (ports.JobTemplate, error) {
	if jt.WorkspaceID == "" {
		jt.WorkspaceID = p.WorkspaceID
	}
	if jt.ProjectID == "" {
		jt.ProjectID = "default"
	}
	if jt.ID == "" {
		jt.ID = "jt-" + uuid.NewString()[:8]
	}
	if jt.Executor == "" {
		jt.Executor = "job.shell"
	}
	if jt.Version <= 0 {
		jt.Version = 1
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: jt.WorkspaceID, ProjectID: jt.ProjectID, Action: "ops.job.write", Resource: "job_template", ResourceID: jt.ID,
	}); err != nil {
		return ports.JobTemplate{}, err
	}
	jt.Digest = materials.SHA256Hex([]byte(jt.Executor + ":" + jt.ScriptBody))
	jt.CreatedBy = p.ID
	jt.CreatedAt = time.Now().UTC()
	if err := s.store.CreateJobTemplate(ctx, jt); err != nil {
		return ports.JobTemplate{}, err
	}
	return jt, nil
}

func (s *Service) ListJobTemplates(ctx context.Context, p kernel.Principal) ([]ports.JobTemplate, error) {
	return s.store.ListJobTemplates(ctx, p.WorkspaceID)
}

// RunBatchJob executes a fixed-version job template across authorized hosts with stable operationId & zero auto-replay (OPS-02, OPS-06).
func (s *Service) RunBatchJob(ctx context.Context, p kernel.Principal, templateID string, version int, hostIDs []string, args map[string]string) (ports.JobRun, error) {
	if len(hostIDs) == 0 {
		return ports.JobRun{}, kernel.NewError(kernel.ErrCodeBadRequest, "targetHosts cannot be empty")
	}
	jt, err := s.store.GetJobTemplate(ctx, p.WorkspaceID, templateID, version)
	if err != nil {
		return ports.JobRun{}, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: jt.ProjectID, Action: "ops.job.execute", Resource: "job_template", ResourceID: jt.ID,
	}); err != nil {
		_ = s.audit.Record(ctx, ports.AuditEvent{
			WorkspaceID: p.WorkspaceID, ProjectID: jt.ProjectID, ActorID: p.ID,
			Action: "ops.job.execute", Resource: "job_template", ResourceID: jt.ID, Outcome: "deny", Reason: err.Error(),
		})
		return ports.JobRun{}, err
	}
	s.mu.RLock()
	ex, ok := s.executors[jt.Executor]
	quotas := s.quotas
	s.mu.RUnlock()
	if !ok || (s.plugins != nil && !s.plugins.IsEnabled(jt.Executor)) {
		return ports.JobRun{}, kernel.NewError(kernel.ErrCodeCapabilityDisabled, fmt.Sprintf("job executor %q is disabled or unavailable", jt.Executor))
	}
	if quotas != nil {
		if err := quotas.CheckQuota(ctx, ports.QuotaCheckRequest{
			WorkspaceID: p.WorkspaceID, ProjectID: jt.ProjectID, PrincipalID: p.ID, Resource: "concurrent_jobs", Requested: 1,
		}); err != nil {
			return ports.JobRun{}, err
		}
	}

	hostsByID := map[string]ports.Host{}
	if allHosts, herr := s.store.ListHosts(ctx, p.WorkspaceID); herr == nil {
		for _, h := range allHosts {
			hostsByID[h.ID] = h
		}
	}

	now := time.Now().UTC()
	run := ports.JobRun{
		ID:              "jrun-" + uuid.NewString()[:10],
		WorkspaceID:     p.WorkspaceID,
		ProjectID:       jt.ProjectID,
		TemplateID:      jt.ID,
		TemplateVersion: jt.Version,
		OperationID:     "op-job-" + uuid.NewString()[:8],
		TargetHosts:     hostIDs,
		ParamsJSON:      "{}",
		Status:          "running",
		ActorID:         p.ID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := s.store.CreateJobRun(ctx, run); err != nil {
		return ports.JobRun{}, err
	}

	var outputs []string
	finalStatus := "succeeded"
	for _, hid := range hostIDs {
		tgt := ports.Target{ID: hid, Name: hid, WorkspaceID: p.WorkspaceID, ProjectID: jt.ProjectID, Facts: map[string]any{}}
		if h, ok := hostsByID[hid]; ok {
			if h.Name != "" {
				tgt.Name = h.Name
			}
			port := h.SSHPort
			if port <= 0 {
				port = 22
			}
			if h.Address != "" {
				tgt.Facts["sshAddr"] = fmt.Sprintf("%s:%d", h.Address, port)
				tgt.Facts["address"] = h.Address
				tgt.Facts["sshPort"] = port
			}
			for lk, lv := range h.Labels {
				tgt.Facts[lk] = lv
			}
		}
		res, err := ex.Execute(ctx, run.OperationID+"-"+hid, tgt, jt.ScriptBody, args)
		if err != nil {
			finalStatus = "failed"
			outputs = append(outputs, fmt.Sprintf("%s: ERROR %v", hid, err))
			break
		}
		if res.Status == "unknown" {
			finalStatus = "unknown"
			outputs = append(outputs, fmt.Sprintf("%s: RESULT_UNKNOWN (zero auto-replay)", hid))
			break
		}
		outputs = append(outputs, fmt.Sprintf("%s: %s (%s)", hid, res.Status, res.Evidence))
	}
	run.Status = finalStatus
	run.OutputSummary = strings.Join(outputs, "; ")
	_ = s.store.UpdateJobRun(ctx, p.WorkspaceID, run.ID, run.Status, run.OutputSummary)
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: jt.ProjectID, ChangeID: run.ID, ActorID: p.ID,
		Action: "ops.job.execute", Resource: "job_run", ResourceID: run.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"templateId":%q,"version":%d,"hosts":%d,"status":%q}`, jt.ID, jt.Version, len(hostIDs), run.Status),
	})
	return run, nil
}

func (s *Service) ListJobRuns(ctx context.Context, p kernel.Principal) ([]ports.JobRun, error) {
	return s.store.ListJobRuns(ctx, p.WorkspaceID)
}
