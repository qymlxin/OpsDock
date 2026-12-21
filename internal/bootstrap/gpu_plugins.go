//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/gpu"
	"example.com/opsdock/internal/modules/ops"
	"example.com/opsdock/internal/ports"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{
			&gpuInventoryFactory{},
			&gpuQuotaFactory{},
			&gpuTelemetryFactory{},
		}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireGPUApp)
}

// --- gpu.inventory ---

type gpuInventoryFactory struct{}

func (f *gpuInventoryFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "gpu.inventory",
		Version:      "1.2.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"gpu.inventory"},
		Permissions:  []string{"gpu.inventory.read", "gpu.inventory.write"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "gpu-compute-nav", Requires: "gpu.inventory"},
		}},
	}
}
func (f *gpuInventoryFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *gpuInventoryFactory) New(map[string]any) (kernel.Plugin, error) { return &gpuInventoryPlugin{}, nil }

type gpuInventoryPlugin struct{}

func (p *gpuInventoryPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	gStore, ok := stRaw.(ports.GPUStore)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement GPUStore")
	}
	coreStore, _ := stRaw.(ports.Store)
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := gpu.NewInventoryService(gStore, coreStore, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	return host.RegisterService("gpu.inventory.service", svc)
}
func (p *gpuInventoryPlugin) Start(context.Context) error  { return nil }
func (p *gpuInventoryPlugin) Health(context.Context) error { return nil }
func (p *gpuInventoryPlugin) Drain(context.Context) error  { return nil }
func (p *gpuInventoryPlugin) Stop(context.Context) error   { return nil }

// --- gpu.quota ---

type gpuQuotaFactory struct{}

func (f *gpuQuotaFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "gpu.quota",
		Version:      "1.2.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "scheduler"},
		Capabilities: []string{"gpu.quota"},
		Permissions:  []string{"gpu.quota.read", "gpu.quota.write", "gpu.lease.request", "gpu.lease.manage"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "gpu-compute-nav", Requires: "gpu.quota"},
		}},
	}
}
func (f *gpuQuotaFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *gpuQuotaFactory) New(map[string]any) (kernel.Plugin, error) { return &gpuQuotaPlugin{}, nil }

type gpuQuotaPlugin struct{}

func (p *gpuQuotaPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	gStore, ok := stRaw.(ports.GPUStore)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement GPUStore")
	}
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := gpu.NewQuotaService(gStore, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	return host.RegisterService("gpu.quota.service", svc)
}
func (p *gpuQuotaPlugin) Start(context.Context) error  { return nil }
func (p *gpuQuotaPlugin) Health(context.Context) error { return nil }
func (p *gpuQuotaPlugin) Drain(context.Context) error  { return nil }
func (p *gpuQuotaPlugin) Stop(context.Context) error   { return nil }

// --- gpu.telemetry ---

type gpuTelemetryFactory struct{}

func (f *gpuTelemetryFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "gpu.telemetry",
		Version:      "1.2.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"gpu.telemetry"},
		Permissions:  []string{"gpu.telemetry.read", "gpu.telemetry.write"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "gpu-compute-nav", Requires: "gpu.telemetry"},
		}},
	}
}
func (f *gpuTelemetryFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *gpuTelemetryFactory) New(map[string]any) (kernel.Plugin, error) { return &gpuTelemetryPlugin{}, nil }

type gpuTelemetryPlugin struct{}

func (p *gpuTelemetryPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	gStore, ok := stRaw.(ports.GPUStore)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement GPUStore")
	}
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := gpu.NewTelemetryService(gStore, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	return host.RegisterService("gpu.telemetry.service", svc)
}
func (p *gpuTelemetryPlugin) Start(context.Context) error  { return nil }
func (p *gpuTelemetryPlugin) Health(context.Context) error { return nil }
func (p *gpuTelemetryPlugin) Drain(context.Context) error  { return nil }
func (p *gpuTelemetryPlugin) Stop(context.Context) error   { return nil }

func wireGPUApp(_ context.Context, app *App) error {
	// Wire ports lookups onto gpu.inventory without lateral module imports
	if raw, ok := app.Ports.Lookup("gpu.inventory.service"); ok && app.Plugins.IsEnabled("gpu.inventory") {
		inv := raw.(*gpu.InventoryService)
		inv.SetK8sInspectorLookup(func() (ports.K8sClusterInspector, bool) {
			if !app.Plugins.IsEnabled("deploy.kubernetes") {
				return nil, false
			}
			r, ok := app.Ports.Lookup("k8s.inspector")
			if !ok {
				return nil, false
			}
			insp, ok := r.(ports.K8sClusterInspector)
			return insp, ok
		})
		inv.SetJobExecutorLookup(func(id string) (ports.JobExecutor, bool) {
			r, ok := app.Ports.Lookup("ops.service")
			if !ok || !app.Plugins.IsEnabled("ops") {
				return nil, false
			}
			return r.(*ops.Service).Executor(id)
		})
	}

	// Background TTL lease reaper when gpu.quota is enabled on scheduler nodes
	if raw, ok := app.Ports.Lookup("gpu.quota.service"); ok && app.Plugins.IsEnabled("gpu.quota") && app.Config.HasRole("scheduler") {
		qSvc := raw.(*gpu.QuotaService)
		app.BackgroundLoops = append(app.BackgroundLoops, func(ctx context.Context) {
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					_, _ = qSvc.ReclaimExpiredLeases(ctx, time.Now().UTC())
				}
			}
		})
	}

	getInv := func() (*gpu.InventoryService, bool) {
		if !app.Plugins.IsEnabled("gpu.inventory") {
			return nil, false
		}
		r, ok := app.Ports.Lookup("gpu.inventory.service")
		if !ok {
			return nil, false
		}
		return r.(*gpu.InventoryService), true
	}
	getQuota := func() (*gpu.QuotaService, bool) {
		if !app.Plugins.IsEnabled("gpu.quota") {
			return nil, false
		}
		r, ok := app.Ports.Lookup("gpu.quota.service")
		if !ok {
			return nil, false
		}
		return r.(*gpu.QuotaService), true
	}
	getTel := func() (*gpu.TelemetryService, bool) {
		if !app.Plugins.IsEnabled("gpu.telemetry") {
			return nil, false
		}
		r, ok := app.Ports.Lookup("gpu.telemetry.service")
		if !ok {
			return nil, false
		}
		return r.(*gpu.TelemetryService), true
	}

	app.HTTP.AddRoutes(func(r chi.Router) {
		// gpu.inventory
		r.Get("/gpu/devices", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getInv()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.inventory plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListDevices(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/gpu/devices/sync", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getInv()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.inventory plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body gpu.SyncRequest
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			items, err := svc.SyncDevices(req.Context(), p, body)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/gpu/devices/{uuid}/cordon", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getInv()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.inventory plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Cordoned bool   `json:"cordoned"`
				Reason   string `json:"reason"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			if err := svc.SetCordon(req.Context(), p, chi.URLParam(req, "uuid"), body.Cordoned, body.Reason); err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"cordoned": body.Cordoned})
		})

		// gpu.quota
		r.Get("/gpu/quotas", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getQuota()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.quota plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListQuotas(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Put("/gpu/quotas", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getQuota()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.quota plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body ports.GPUQuota
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			q, err := svc.UpsertQuota(req.Context(), p, body)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, q)
		})
		r.Get("/gpu/leases", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getQuota()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.quota plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListLeases(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/gpu/leases", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getQuota()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.quota plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body gpu.LeaseRequest
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			l, err := svc.RequestLease(req.Context(), p, body)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, l)
		})
		r.Post("/gpu/leases/{id}/renew", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getQuota()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.quota plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				ExtendSeconds int `json:"extendSeconds"`
			}
			_ = json.NewDecoder(req.Body).Decode(&body)
			l, err := svc.RenewLease(req.Context(), p, chi.URLParam(req, "id"), body.ExtendSeconds)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, l)
		})
		r.Post("/gpu/leases/{id}/release", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getQuota()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.quota plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Preempt bool   `json:"preempt"`
				Reason  string `json:"reason"`
			}
			_ = json.NewDecoder(req.Body).Decode(&body)
			l, err := svc.ReleaseLease(req.Context(), p, chi.URLParam(req, "id"), body.Preempt, body.Reason)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, l)
		})
		r.Post("/gpu/leases/reclaim", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getQuota()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.quota plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			if !p.IsAdmin {
				if err := kernel.EnforceAuthz(req.Context(), app.Authz, kernel.AuthzRequest{
					Principal: p, WorkspaceID: p.WorkspaceID, Action: "gpu.lease.manage", Resource: "gpu_lease",
				}); err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
			}
			n, err := svc.ReclaimExpiredLeases(req.Context(), time.Now().UTC())
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"reclaimed": n})
		})

		// gpu.telemetry
		r.Get("/gpu/telemetry", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getTel()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.telemetry plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			limit, _ := strconv.Atoi(req.URL.Query().Get("limit"))
			items, err := svc.ListSamples(req.Context(), p, req.URL.Query().Get("deviceUuid"), limit)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/gpu/telemetry/ingest", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getTel()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.telemetry plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body ports.GPUTelemetrySample
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			sm, err := svc.IngestSample(req.Context(), p, body)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, sm)
		})
		r.Get("/gpu/telemetry/recommendations", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getTel()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gpu.telemetry plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.GenerateFinOpsRecommendations(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
	})

	return nil
}
