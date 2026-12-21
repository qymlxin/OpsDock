package gpu

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// --- 1. gpu.inventory: Node/Card/VRAM/CUDA/MIG/Health Inventory & Multi-Source Collectors ---

type InventoryService struct {
	store       ports.GPUStore
	coreStore   ports.Store
	authz       kernel.Authorizer
	audit       ports.AuditWriter
	k8sInspect  func() (ports.K8sClusterInspector, bool)
	jobExec     func(id string) (ports.JobExecutor, bool)
	httpClient  *http.Client
}

func NewInventoryService(store ports.GPUStore, coreStore ports.Store, authz kernel.Authorizer, audit ports.AuditWriter) *InventoryService {
	return &InventoryService{
		store:      store,
		coreStore:  coreStore,
		authz:      authz,
		audit:      audit,
		httpClient: &http.Client{Timeout: 8 * time.Second},
	}
}

func (s *InventoryService) SetK8sInspectorLookup(fn func() (ports.K8sClusterInspector, bool)) {
	s.k8sInspect = fn
}

func (s *InventoryService) SetJobExecutorLookup(fn func(id string) (ports.JobExecutor, bool)) {
	s.jobExec = fn
}

func (s *InventoryService) ListDevices(ctx context.Context, p kernel.Principal) ([]ports.GPUDevice, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "gpu.inventory.read", Resource: "gpu_device",
	}); err != nil {
		return nil, err
	}
	return s.store.ListGPUDevices(ctx, p.WorkspaceID)
}

type SyncRequest struct {
	Source      string `json:"source"` // sandbox | ssh-nvidia-smi | dcgm-http | k8s-labels
	NodeName    string `json:"nodeName,omitempty"`
	TargetID    string `json:"targetId,omitempty"`
	EndpointURL string `json:"endpointUrl,omitempty"`
	SSHAddr     string `json:"sshAddr,omitempty"`
	RawOutput   string `json:"rawOutput,omitempty"` // optional direct payload for offline/test ingestion
}

func (s *InventoryService) SyncDevices(ctx context.Context, p kernel.Principal, req SyncRequest) ([]ports.GPUDevice, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "gpu.inventory.write", Resource: "gpu_device",
	}); err != nil {
		return nil, err
	}
	src := strings.ToLower(strings.TrimSpace(req.Source))
	if src == "" {
		src = "sandbox"
	}
	now := time.Now().UTC()
	var discovered []ports.GPUDevice

	switch src {
	case "sandbox":
		node := req.NodeName
		if node == "" {
			node = "gpu-sandbox-01"
		}
		discovered = []ports.GPUDevice{
			{
				ID: "gdev-" + node + "-0", WorkspaceID: p.WorkspaceID, NodeName: node, UUID: "GPU-SANDBOX-" + node + "-0",
				Model: "NVIDIA A100-SXM4-80GB", VRAMMiB: 81920, CUDAVersion: "12.4", MIGProfile: "3g.40gb",
				CollectorSource: "sandbox", HealthStatus: "healthy", Labels: map[string]string{"gpu.tier": "training", "mig.capable": "true"}, UpdatedAt: now,
			},
			{
				ID: "gdev-" + node + "-1", WorkspaceID: p.WorkspaceID, NodeName: node, UUID: "GPU-SANDBOX-" + node + "-1",
				Model: "NVIDIA L40S", VRAMMiB: 49152, CUDAVersion: "12.2", MIGProfile: "",
				CollectorSource: "sandbox", HealthStatus: "healthy", Labels: map[string]string{"gpu.tier": "inference"}, UpdatedAt: now,
			},
		}

	case "ssh-nvidia-smi":
		rawCSV := strings.TrimSpace(req.RawOutput)
		node := req.NodeName
		if node == "" {
			node = "gpu-ssh-node"
		}
		if rawCSV == "" {
			if s.jobExec == nil {
				return nil, kernel.NewError(kernel.ErrCodeUnavailable, "ssh job executor lookup unavailable")
			}
			ex, ok := s.jobExec("job.ssh")
			if !ok {
				return nil, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "job.ssh plugin not enabled for ssh-nvidia-smi collection")
			}
			cmd := "nvidia-smi --query-gpu=uuid,name,memory.total,driver_version,mig.mode.current --format=csv,noheader,nounits"
			res, err := ex.Execute(ctx, "gpu-smi-"+uuid.NewString()[:8], ports.Target{ID: node, Name: req.SSHAddr}, cmd, map[string]string{"_sshAddr": req.SSHAddr})
			if err != nil {
				return nil, kernel.WrapError(kernel.ErrCodeUnavailable, "ssh nvidia-smi failed", err)
			}
			rawCSV = res.Evidence
		}
		parsed, err := ParseNvidiaSMICSV(p.WorkspaceID, node, rawCSV, now)
		if err != nil {
			return nil, err
		}
		discovered = parsed

	case "dcgm-http":
		payload := strings.TrimSpace(req.RawOutput)
		node := req.NodeName
		if node == "" {
			node = "dcgm-node"
		}
		if payload == "" {
			if req.EndpointURL == "" {
				return nil, kernel.NewError(kernel.ErrCodeBadRequest, "endpointUrl or rawOutput is required for dcgm-http")
			}
			httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, req.EndpointURL, nil)
			if err != nil {
				return nil, kernel.WrapError(kernel.ErrCodeBadRequest, "invalid dcgm endpoint url", err)
			}
			resp, err := s.httpClient.Do(httpReq)
			if err != nil {
				return nil, kernel.WrapError(kernel.ErrCodeUnavailable, "dcgm http scrape failed", err)
			}
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
			_ = resp.Body.Close()
			if resp.StatusCode >= 400 {
				return nil, kernel.NewError(kernel.ErrCodeUnavailable, fmt.Sprintf("dcgm exporter returned HTTP %d", resp.StatusCode))
			}
			payload = string(b)
		}
		devs, _ := ParseDCGMPrometheus(p.WorkspaceID, node, payload, now)
		discovered = devs

	case "k8s-labels":
		if s.k8sInspect == nil {
			return nil, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "deploy.kubernetes k8s.inspector port unavailable")
		}
		insp, ok := s.k8sInspect()
		if !ok {
			return nil, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "deploy.kubernetes plugin not enabled")
		}
		var tgt ports.Target
		if req.TargetID != "" && s.coreStore != nil {
			if t, err := s.coreStore.GetTarget(ctx, p.WorkspaceID, req.TargetID); err == nil {
				tgt = t
			}
		}
		nodes, err := insp.ListGPUNodes(ctx, tgt)
		if err != nil {
			return nil, err
		}
		for _, n := range nodes {
			cnt := n.GPUCount
			if cnt <= 0 {
				cnt = 1
			}
			for i := 0; i < cnt; i++ {
				uid := fmt.Sprintf("K8S-%s-GPU-%d", n.NodeName, i)
				health := "healthy"
				if !n.Healthy {
					health = "degraded"
				}
				discovered = append(discovered, ports.GPUDevice{
					ID: "gdev-" + uid, WorkspaceID: p.WorkspaceID, NodeName: n.NodeName, UUID: uid,
					Model: n.GPUModel, VRAMMiB: n.VRAMMiB, CUDAVersion: n.CUDAVersion, MIGProfile: n.MIGProfile,
					CollectorSource: "k8s-labels", HealthStatus: health, Cordoned: n.Cordoned, Labels: n.Labels, UpdatedAt: now,
				})
			}
		}

	default:
		return nil, kernel.NewError(kernel.ErrCodeBadRequest, fmt.Sprintf("unsupported gpu collector source %q", src))
	}

	for _, d := range discovered {
		if err := s.store.UpsertGPUDevice(ctx, d); err != nil {
			return nil, err
		}
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "gpu.inventory.sync", Resource: "gpu_device", Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"source":%q,"count":%d}`, src, len(discovered)),
	})
	return s.store.ListGPUDevices(ctx, p.WorkspaceID)
}

func (s *InventoryService) SetCordon(ctx context.Context, p kernel.Principal, deviceUUID string, cordoned bool, reason string) error {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "gpu.inventory.write", Resource: "gpu_device", ResourceID: deviceUUID,
	}); err != nil {
		return err
	}
	health := "healthy"
	if cordoned {
		health = "faulty"
	}
	if err := s.store.SetGPUDeviceCordon(ctx, p.WorkspaceID, deviceUUID, cordoned, reason, health); err != nil {
		return err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "gpu.device.cordon", Resource: "gpu_device", ResourceID: deviceUUID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"cordoned":%v,"reason":%q}`, cordoned, reason),
	})
	return nil
}

// ParseNvidiaSMICSV parses CSV rows from:
// nvidia-smi --query-gpu=uuid,name,memory.total,cuda_version_or_driver,mig.mode.current --format=csv,noheader,nounits
func ParseNvidiaSMICSV(workspaceID, nodeName, raw string, now time.Time) ([]ports.GPUDevice, error) {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	out := make([]ports.GPUDevice, 0, len(lines))
	for idx, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(strings.ToLower(line), "uuid,") {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 3 {
			return nil, kernel.NewError(kernel.ErrCodeSchemaInvalid, fmt.Sprintf("malformed nvidia-smi CSV line %d", idx+1))
		}
		uid := strings.TrimSpace(parts[0])
		model := strings.TrimSpace(parts[1])
		vramStr := strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(parts[2], "MiB"), "MB"))
		vram, _ := strconv.ParseInt(strings.TrimSpace(vramStr), 10, 64)
		cudaVer := ""
		if len(parts) >= 4 {
			cudaVer = strings.TrimSpace(parts[3])
		}
		mig := ""
		if len(parts) >= 5 {
			m := strings.TrimSpace(parts[4])
			if m != "" && !strings.EqualFold(m, "disabled") && !strings.EqualFold(m, "[n/a]") && !strings.EqualFold(m, "n/a") {
				mig = m
			}
		}
		out = append(out, ports.GPUDevice{
			ID: "gdev-" + uid, WorkspaceID: workspaceID, NodeName: nodeName, UUID: uid,
			Model: model, VRAMMiB: vram, CUDAVersion: cudaVer, MIGProfile: mig,
			CollectorSource: "ssh-nvidia-smi", HealthStatus: "healthy", UpdatedAt: now,
		})
	}
	return out, nil
}

// ParseDCGMPrometheus parses standard Prometheus text exposition format emitted by NVIDIA DCGM Exporter.
// Extracts both GPU devices and telemetry samples (util, fb_used, fb_free, temp, ecc_sbe, ecc_dbe, xid).
func ParseDCGMPrometheus(workspaceID, defaultNode, text string, now time.Time) ([]ports.GPUDevice, []ports.GPUTelemetrySample) {
	type agg struct {
		uuid, node, model, mig string
		util, temp             float64
		fbUsed, fbFree         int64
		sbe, dbe               int64
		xid                    int
	}
	byUUID := map[string]*agg{}
	get := func(labels map[string]string) *agg {
		uid := labels["UUID"]
		if uid == "" {
			uid = labels["gpu"]
		}
		if uid == "" {
			uid = "GPU-DCGM-0"
		}
		a, ok := byUUID[uid]
		if !ok {
			a = &agg{uuid: uid, node: defaultNode}
			byUUID[uid] = a
		}
		if h := labels["Hostname"]; h != "" {
			a.node = h
		}
		if m := labels["modelName"]; m != "" {
			a.model = m
		}
		if mig := labels["GPU_I_PROFILE"]; mig != "" {
			a.mig = mig
		}
		return a
	}

	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		metricName, labels, val, ok := parsePromSampleLine(line)
		if !ok {
			continue
		}
		a := get(labels)
		switch metricName {
		case "DCGM_FI_DEV_GPU_UTIL":
			a.util = val
		case "DCGM_FI_DEV_FB_USED":
			a.fbUsed = int64(val)
		case "DCGM_FI_DEV_FB_FREE":
			a.fbFree = int64(val)
		case "DCGM_FI_DEV_GPU_TEMP":
			a.temp = val
		case "DCGM_FI_DEV_ECC_SBE_VOL_TOTAL":
			a.sbe = int64(val)
		case "DCGM_FI_DEV_ECC_DBE_VOL_TOTAL":
			a.dbe = int64(val)
		case "DCGM_FI_DEV_XID_ERRORS":
			a.xid = int(val)
		}
	}

	devs := make([]ports.GPUDevice, 0, len(byUUID))
	samples := make([]ports.GPUTelemetrySample, 0, len(byUUID))
	for _, a := range byUUID {
		totalMiB := a.fbUsed + a.fbFree
		if a.model == "" {
			a.model = "NVIDIA GPU"
		}
		health := "healthy"
		cordoned := false
		cordonReason := ""
		if a.xid > 0 || a.dbe > 0 {
			health = "faulty"
			cordoned = true
			cordonReason = fmt.Sprintf("DCGM fault detected (xid=%d, ecc_dbe=%d)", a.xid, a.dbe)
		}
		devs = append(devs, ports.GPUDevice{
			ID: "gdev-" + a.uuid, WorkspaceID: workspaceID, NodeName: a.node, UUID: a.uuid,
			Model: a.model, VRAMMiB: totalMiB, MIGProfile: a.mig,
			CollectorSource: "dcgm-http", HealthStatus: health, Cordoned: cordoned, CordonReason: cordonReason, UpdatedAt: now,
		})
		samples = append(samples, ports.GPUTelemetrySample{
			ID: "gtel-" + uuid.NewString()[:8], WorkspaceID: workspaceID, DeviceUUID: a.uuid, NodeName: a.node,
			UtilizationPct: a.util, MemoryUsedMiB: a.fbUsed, MemoryTotalMiB: totalMiB,
			TemperatureC: a.temp, ECCSBE: a.sbe, ECCDBE: a.dbe, XIDCode: a.xid, SampledAt: now,
		})
	}
	return devs, samples
}

func parsePromSampleLine(line string) (string, map[string]string, float64, bool) {
	labels := map[string]string{}
	idxBrace := strings.IndexByte(line, '{')
	var name, rest string
	if idxBrace >= 0 {
		name = strings.TrimSpace(line[:idxBrace])
		endBrace := strings.IndexByte(line[idxBrace:], '}')
		if endBrace < 0 {
			return "", nil, 0, false
		}
		lblStr := line[idxBrace+1 : idxBrace+endBrace]
		rest = strings.TrimSpace(line[idxBrace+endBrace+1:])
		for _, pair := range strings.Split(lblStr, ",") {
			kv := strings.SplitN(strings.TrimSpace(pair), "=", 2)
			if len(kv) == 2 {
				labels[strings.TrimSpace(kv[0])] = strings.Trim(strings.TrimSpace(kv[1]), `"`)
			}
		}
	} else {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return "", nil, 0, false
		}
		name = fields[0]
		rest = fields[1]
	}
	valFields := strings.Fields(rest)
	if len(valFields) == 0 {
		return "", nil, 0, false
	}
	val, err := strconv.ParseFloat(valFields[0], 64)
	if err != nil {
		return "", nil, 0, false
	}
	return name, labels, val, true
}

// --- 2. gpu.quota: GPU Card/VRAM/MIG Quotas, TTL Leases, Preemption Protection & Expiry Reaper ---

type QuotaService struct {
	store ports.GPUStore
	authz kernel.Authorizer
	audit ports.AuditWriter
}

func NewQuotaService(store ports.GPUStore, authz kernel.Authorizer, audit ports.AuditWriter) *QuotaService {
	return &QuotaService{store: store, authz: authz, audit: audit}
}

func (s *QuotaService) ListQuotas(ctx context.Context, p kernel.Principal) ([]ports.GPUQuota, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "gpu.quota.read", Resource: "gpu_quota",
	}); err != nil {
		return nil, err
	}
	return s.store.ListGPUQuotas(ctx, p.WorkspaceID)
}

func (s *QuotaService) UpsertQuota(ctx context.Context, p kernel.Principal, q ports.GPUQuota) (ports.GPUQuota, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "gpu.quota.write", Resource: "gpu_quota",
	}); err != nil {
		return ports.GPUQuota{}, err
	}
	q.WorkspaceID = p.WorkspaceID
	q.ScopeType = strings.ToLower(strings.TrimSpace(q.ScopeType))
	q.ScopeID = strings.TrimSpace(q.ScopeID)
	if q.ScopeType != "workspace" && q.ScopeType != "project" {
		return ports.GPUQuota{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "scopeType must be workspace or project")
	}
	if q.ScopeType == "workspace" && q.ScopeID == "" {
		q.ScopeID = p.WorkspaceID
	}
	if q.ID == "" {
		q.ID = "gqta-" + uuid.NewString()[:8]
	}
	q.UpdatedBy = p.ID
	q.UpdatedAt = time.Now().UTC()
	if err := s.store.UpsertGPUQuota(ctx, q); err != nil {
		return ports.GPUQuota{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "gpu.quota.upsert", Resource: "gpu_quota", ResourceID: q.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"scopeType":%q,"scopeId":%q,"maxCards":%d,"maxVramMiB":%d,"maxMigSlices":%d}`, q.ScopeType, q.ScopeID, q.MaxCards, q.MaxVRAMMiB, q.MaxMIGSlices),
	})
	return q, nil
}

type LeaseRequest struct {
	ProjectID           string   `json:"projectId"`
	DeviceIDs           []string `json:"deviceIds,omitempty"`
	Cards               int      `json:"cards"`
	VRAMMiB             int64    `json:"vramMiB"`
	MIGProfile          string   `json:"migProfile,omitempty"`
	MIGSlices           int      `json:"migSlices,omitempty"`
	TTLSeconds          int      `json:"ttlSeconds"`
	Priority            int      `json:"priority,omitempty"`
	PreemptionProtected bool     `json:"preemptionProtected,omitempty"`
	Reason              string   `json:"reason,omitempty"`
}

func (s *QuotaService) RequestLease(ctx context.Context, p kernel.Principal, req LeaseRequest) (ports.GPULease, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: req.ProjectID, Action: "gpu.lease.request", Resource: "gpu_lease",
	}); err != nil {
		return ports.GPULease{}, err
	}
	if req.ProjectID == "" {
		req.ProjectID = "default"
	}
	if req.Cards <= 0 && req.MIGSlices <= 0 {
		req.Cards = 1
	}
	ttl := time.Duration(req.TTLSeconds) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}

	// Block requesting explicitly cordoned or faulty GPU devices
	if len(req.DeviceIDs) > 0 {
		devs, _ := s.store.ListGPUDevices(ctx, p.WorkspaceID)
		byUUID := map[string]ports.GPUDevice{}
		for _, d := range devs {
			byUUID[d.UUID] = d
		}
		for _, uid := range req.DeviceIDs {
			if d, ok := byUUID[uid]; ok && (d.Cordoned || d.HealthStatus == "faulty") {
				return ports.GPULease{}, kernel.NewError(kernel.ErrCodeConflict, fmt.Sprintf("gpu device %s is cordoned or faulty (%s)", uid, d.CordonReason))
			}
		}
	}

	// Enforce GPU quotas (cards, VRAM MiB, MIG slices) -> return HTTP 422 QUOTA_EXCEEDED
	quotas, err := s.store.ListGPUQuotas(ctx, p.WorkspaceID)
	if err != nil {
		return ports.GPULease{}, err
	}
	leases, err := s.store.ListGPULeases(ctx, p.WorkspaceID)
	if err != nil {
		return ports.GPULease{}, err
	}
	now := time.Now().UTC()
	for _, q := range quotas {
		matches := (q.ScopeType == "workspace" && (q.ScopeID == p.WorkspaceID || q.ScopeID == "*")) ||
			(q.ScopeType == "project" && (q.ScopeID == req.ProjectID || q.ScopeID == "*"))
		if !matches {
			continue
		}
		var usedCards, usedMIG int
		var usedVRAM int64
		for _, l := range leases {
			if l.Status != "active" || !l.ExpiresAt.After(now) {
				continue
			}
			if q.ScopeType == "project" && l.ProjectID != req.ProjectID {
				continue
			}
			usedCards += l.Cards
			usedVRAM += l.VRAMMiB
			usedMIG += l.MIGSlices
		}
		if q.MaxCards > 0 && usedCards+req.Cards > q.MaxCards {
			return ports.GPULease{}, kernel.NewError(kernel.ErrCodeQuotaExceeded,
				fmt.Sprintf("gpu card quota exceeded for %s %s (%d > %d)", q.ScopeType, q.ScopeID, usedCards+req.Cards, q.MaxCards),
			).WithRetryable(false).WithDetails(map[string]any{"resource": "gpu.cards", "used": usedCards, "requested": req.Cards, "limit": q.MaxCards})
		}
		if q.MaxVRAMMiB > 0 && usedVRAM+req.VRAMMiB > q.MaxVRAMMiB {
			return ports.GPULease{}, kernel.NewError(kernel.ErrCodeQuotaExceeded,
				fmt.Sprintf("gpu VRAM quota exceeded for %s %s (%d MiB > %d MiB)", q.ScopeType, q.ScopeID, usedVRAM+req.VRAMMiB, q.MaxVRAMMiB),
			).WithRetryable(false).WithDetails(map[string]any{"resource": "gpu.vram_mib", "used": usedVRAM, "requested": req.VRAMMiB, "limit": q.MaxVRAMMiB})
		}
		if q.MaxMIGSlices > 0 && usedMIG+req.MIGSlices > q.MaxMIGSlices {
			return ports.GPULease{}, kernel.NewError(kernel.ErrCodeQuotaExceeded,
				fmt.Sprintf("gpu MIG slice quota exceeded for %s %s (%d > %d)", q.ScopeType, q.ScopeID, usedMIG+req.MIGSlices, q.MaxMIGSlices),
			).WithRetryable(false).WithDetails(map[string]any{"resource": "gpu.mig_slices", "used": usedMIG, "requested": req.MIGSlices, "limit": q.MaxMIGSlices})
		}
	}

	lease := ports.GPULease{
		ID:                  "glease-" + uuid.NewString()[:8],
		WorkspaceID:         p.WorkspaceID,
		ProjectID:           req.ProjectID,
		PrincipalID:         p.ID,
		DeviceIDs:           req.DeviceIDs,
		Cards:               req.Cards,
		VRAMMiB:             req.VRAMMiB,
		MIGProfile:          req.MIGProfile,
		MIGSlices:           req.MIGSlices,
		Priority:            req.Priority,
		PreemptionProtected: req.PreemptionProtected,
		Status:              "active",
		Reason:              req.Reason,
		ExpiresAt:           now.Add(ttl),
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if err := s.store.CreateGPULease(ctx, lease); err != nil {
		return ports.GPULease{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: req.ProjectID, ActorID: p.ID, Action: "gpu.lease.request", Resource: "gpu_lease", ResourceID: lease.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"cards":%d,"vramMiB":%d,"migSlices":%d,"preemptionProtected":%v,"expiresAt":%q}`, lease.Cards, lease.VRAMMiB, lease.MIGSlices, lease.PreemptionProtected, lease.ExpiresAt.Format(time.RFC3339)),
	})
	return lease, nil
}

func (s *QuotaService) ListLeases(ctx context.Context, p kernel.Principal) ([]ports.GPULease, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "gpu.quota.read", Resource: "gpu_lease",
	}); err != nil {
		return nil, err
	}
	return s.store.ListGPULeases(ctx, p.WorkspaceID)
}

func (s *QuotaService) RenewLease(ctx context.Context, p kernel.Principal, leaseID string, extendSeconds int) (ports.GPULease, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "gpu.lease.request", Resource: "gpu_lease", ResourceID: leaseID,
	}); err != nil {
		return ports.GPULease{}, err
	}
	l, err := s.store.GetGPULease(ctx, p.WorkspaceID, leaseID)
	if err != nil {
		return ports.GPULease{}, err
	}
	if l.Status != "active" {
		return ports.GPULease{}, kernel.NewError(kernel.ErrCodeConflict, "only active GPU leases can be renewed")
	}
	if extendSeconds <= 0 {
		extendSeconds = 3600
	}
	l.ExpiresAt = l.ExpiresAt.Add(time.Duration(extendSeconds) * time.Second)
	l.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateGPULease(ctx, l); err != nil {
		return ports.GPULease{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: l.ProjectID, ActorID: p.ID, Action: "gpu.lease.renew", Resource: "gpu_lease", ResourceID: l.ID, Outcome: "ok",
	})
	return l, nil
}

// ReleaseLease releases or preempts a lease; preemptionProtected leases reject preemptive release by non-owners.
func (s *QuotaService) ReleaseLease(ctx context.Context, p kernel.Principal, leaseID string, preempt bool, reason string) (ports.GPULease, error) {
	l, err := s.store.GetGPULease(ctx, p.WorkspaceID, leaseID)
	if err != nil {
		return ports.GPULease{}, err
	}
	if l.PrincipalID != p.ID {
		if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: l.ProjectID, Action: "gpu.lease.manage", Resource: "gpu_lease", ResourceID: leaseID,
		}); err != nil {
			return ports.GPULease{}, err
		}
	}
	if preempt && l.PreemptionProtected {
		return ports.GPULease{}, kernel.NewError(kernel.ErrCodeForbidden, "lease is preemption-protected and cannot be preempted")
	}
	if preempt {
		l.Status = "preempted"
	} else {
		l.Status = "released"
	}
	if reason != "" {
		l.Reason = reason
	}
	l.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateGPULease(ctx, l); err != nil {
		return ports.GPULease{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: l.ProjectID, ActorID: p.ID, Action: "gpu.lease." + l.Status, Resource: "gpu_lease", ResourceID: l.ID, Outcome: "ok",
	})
	return l, nil
}

// ReclaimExpiredLeases automatically expires overdue GPU leases across all workspaces (called by scheduler).
func (s *QuotaService) ReclaimExpiredLeases(ctx context.Context, now time.Time) (int, error) {
	active, err := s.store.ListAllActiveGPULeases(ctx)
	if err != nil {
		return 0, err
	}
	reclaimed := 0
	for _, l := range active {
		if l.Status == "active" && !now.Before(l.ExpiresAt) {
			l.Status = "expired"
			l.UpdatedAt = now
			if err := s.store.UpdateGPULease(ctx, l); err == nil {
				_ = s.audit.Record(ctx, ports.AuditEvent{
					WorkspaceID: l.WorkspaceID, ProjectID: l.ProjectID, ActorID: "system-gpu-reclaimer",
					Action: "gpu.lease.expired", Resource: "gpu_lease", ResourceID: l.ID, Outcome: "ok",
				})
				reclaimed++
			}
		}
	}
	return reclaimed, nil
}

// --- 3. gpu.telemetry: Utilization/Temp/ECC/XID Monitoring, Faulty Card Isolation & Idle FinOps Advice ---

type TelemetryService struct {
	store ports.GPUStore
	authz kernel.Authorizer
	audit ports.AuditWriter
}

func NewTelemetryService(store ports.GPUStore, authz kernel.Authorizer, audit ports.AuditWriter) *TelemetryService {
	return &TelemetryService{store: store, authz: authz, audit: audit}
}

func (s *TelemetryService) IngestSample(ctx context.Context, p kernel.Principal, sample ports.GPUTelemetrySample) (ports.GPUTelemetrySample, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "gpu.telemetry.write", Resource: "gpu_telemetry", ResourceID: sample.DeviceUUID,
	}); err != nil {
		return ports.GPUTelemetrySample{}, err
	}
	if sample.DeviceUUID == "" {
		return ports.GPUTelemetrySample{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "deviceUuid is required")
	}
	sample.WorkspaceID = p.WorkspaceID
	if sample.ID == "" {
		sample.ID = "gtel-" + uuid.NewString()[:8]
	}
	if sample.SampledAt.IsZero() {
		sample.SampledAt = time.Now().UTC()
	}
	if err := s.store.RecordGPUTelemetry(ctx, sample); err != nil {
		return ports.GPUTelemetrySample{}, err
	}
	// Automatic faulty isolation marking on uncorrectable ECC DBE or fatal XID errors
	if sample.XIDCode > 0 || sample.ECCDBE > 0 {
		reason := fmt.Sprintf("telemetry fault: xid=%d ecc_dbe=%d", sample.XIDCode, sample.ECCDBE)
		_ = s.store.SetGPUDeviceCordon(ctx, p.WorkspaceID, sample.DeviceUUID, true, reason, "faulty")
		_ = s.audit.Record(ctx, ports.AuditEvent{
			WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "gpu.telemetry.fault_cordon", Resource: "gpu_device", ResourceID: sample.DeviceUUID, Outcome: "ok",
			DetailsJSON: fmt.Sprintf(`{"xidCode":%d,"eccDbe":%d}`, sample.XIDCode, sample.ECCDBE),
		})
	}
	return sample, nil
}

func (s *TelemetryService) ListSamples(ctx context.Context, p kernel.Principal, deviceUUID string, limit int) ([]ports.GPUTelemetrySample, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "gpu.telemetry.read", Resource: "gpu_telemetry",
	}); err != nil {
		return nil, err
	}
	return s.store.ListGPUTelemetry(ctx, p.WorkspaceID, deviceUUID, limit)
}

// GenerateFinOpsRecommendations produces read-only idle-card and fault-cordon optimization suggestions (zero auto-release).
func (s *TelemetryService) GenerateFinOpsRecommendations(ctx context.Context, p kernel.Principal) ([]ports.GPUFinOpsRecommendation, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "gpu.telemetry.read", Resource: "gpu_telemetry",
	}); err != nil {
		return nil, err
	}
	devs, err := s.store.ListGPUDevices(ctx, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	samples, err := s.store.ListGPUTelemetry(ctx, p.WorkspaceID, "", 500)
	if err != nil {
		return nil, err
	}
	type stat struct {
		sum float64
		cnt int
		xid int
		dbe int64
	}
	stats := map[string]*stat{}
	for _, sm := range samples {
		st, ok := stats[sm.DeviceUUID]
		if !ok {
			st = &stat{}
			stats[sm.DeviceUUID] = st
		}
		st.sum += sm.UtilizationPct
		st.cnt++
		if sm.XIDCode > 0 {
			st.xid = sm.XIDCode
		}
		if sm.ECCDBE > st.dbe {
			st.dbe = sm.ECCDBE
		}
	}
	out := []ports.GPUFinOpsRecommendation{}
	for _, d := range devs {
		st := stats[d.UUID]
		if d.Cordoned || d.HealthStatus == "faulty" || (st != nil && (st.xid > 0 || st.dbe > 0)) {
			out = append(out, ports.GPUFinOpsRecommendation{
				DeviceUUID:     d.UUID,
				NodeName:       d.NodeName,
				Model:          d.Model,
				SuggestionCode: "fault_cordon",
				MessageZh:      fmt.Sprintf("显卡 %s 检测到故障/隔离（%s），建议硬件巡检并保持隔离禁发新租约", d.UUID, d.CordonReason),
				MessageEn:      fmt.Sprintf("GPU %s flagged faulty/cordoned (%s); schedule hardware inspection and keep cordoned", d.UUID, d.CordonReason),
			})
			continue
		}
		if st != nil && st.cnt > 0 {
			avg := st.sum / float64(st.cnt)
			if avg < 10.0 {
				out = append(out, ports.GPUFinOpsRecommendation{
					DeviceUUID:     d.UUID,
					NodeName:       d.NodeName,
					Model:          d.Model,
					AvgUtilPct:     avg,
					SuggestionCode: "idle_reclaim",
					MessageZh:      fmt.Sprintf("显卡 %s 平均利用率仅 %.1f%%，建议回收闲置租约或切分 MIG 提升算力密度（仅建议，零自动释放）", d.UUID, avg),
					MessageEn:      fmt.Sprintf("GPU %s averages %.1f%% utilization; consider reclaiming idle lease or enabling MIG partitioning (read-only advice)", d.UUID, avg),
				})
			}
		}
	}
	return out, nil
}
