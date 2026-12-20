//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/ecosystem"
	"example.com/opsdock/internal/ports"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{&ecosystemModuleFactory{}}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireEcosystemApp)
}

type ecosystemModuleFactory struct{}

func (f *ecosystemModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "ecosystem",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"obs.slo", "obs.incidents", "obs.traces", "db.mq", "db.restore_drills", "db.dialects", "db.rls", "tpl.external_cfg", "run.crd_gitops", "gw.adapters", "ops.patching", "ci.quotas", "iam.rotation", "iam.audit_export"},
		Permissions:  []string{"ecosystem.read", "ecosystem.write"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "ecosystem-nav", Requires: "obs.slo"},
		}},
	}
}
func (f *ecosystemModuleFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *ecosystemModuleFactory) New(map[string]any) (kernel.Plugin, error) { return &ecosystemPlugin{}, nil }

type ecosystemPlugin struct{}

func (p *ecosystemPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	coreStore := stRaw.(ports.Store)
	ecoStore, ok := stRaw.(ports.EcosystemStore)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement EcosystemStore")
	}
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := ecosystem.NewService(coreStore, ecoStore, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	return host.RegisterService("ecosystem.service", svc)
}
func (p *ecosystemPlugin) Start(context.Context) error  { return nil }
func (p *ecosystemPlugin) Health(context.Context) error { return nil }
func (p *ecosystemPlugin) Drain(context.Context) error  { return nil }
func (p *ecosystemPlugin) Stop(context.Context) error   { return nil }

func wireEcosystemApp(_ context.Context, app *App) error {
	getSvc := func() (*ecosystem.Service, bool) {
		if !app.Plugins.IsEnabled("ecosystem") {
			return nil, false
		}
		raw, ok := app.Ports.Lookup("ecosystem.service")
		if !ok {
			return nil, false
		}
		return raw.(*ecosystem.Service), true
	}

	app.HTTP.AddRoutes(func(r chi.Router) {
		// OBS-08: Incidents
		r.Get("/ecosystem/incidents", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListIncidents(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/ecosystem/incidents", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var inc ports.Incident
			if err := json.NewDecoder(req.Body).Decode(&inc); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertIncident(req.Context(), p, inc)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})

		// OBS-09: SLOs
		r.Get("/ecosystem/slos", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListSLOs(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/ecosystem/slos", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var slo ports.SLODefinition
			if err := json.NewDecoder(req.Body).Decode(&slo); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertSLO(req.Context(), p, slo)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})

		// OBS-07: Trace Correlation
		r.Post("/ecosystem/traces/correlate", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				TraceID        string            `json:"traceId"`
				ServiceID      string            `json:"serviceId"`
				ServiceVersion string            `json:"serviceVersion"`
				ErrorSummary   string            `json:"errorSummary"`
				Headers        map[string]string `json:"headers"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.CorrelateTrace(req.Context(), p, body.TraceID, body.ServiceID, body.ServiceVersion, body.ErrorSummary, body.Headers)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		// DB-14: MQ Topics & Controlled Replay
		r.Get("/ecosystem/mq/topics", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListMQTopics(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/ecosystem/mq/topics", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var t ports.MQTopic
			if err := json.NewDecoder(req.Body).Decode(&t); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertMQTopic(req.Context(), p, t)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})
		r.Post("/ecosystem/mq/topics/{id}/replay", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				OffsetApproved bool `json:"offsetApproved"`
				IdempotencyAck bool `json:"idempotencyAck"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.ReplayMQDLQ(req.Context(), p, chi.URLParam(req, "id"), body.OffsetApproved, body.IdempotencyAck)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		// DB-10/11/13: DB Restore Drills, Dialect Matrix & Tenant RLS
		r.Get("/ecosystem/db/restore-drills", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListDBRestoreDrills(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/ecosystem/db/restore-drills", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var d ports.DBRestoreDrill
			if err := json.NewDecoder(req.Body).Decode(&d); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := svc.RecordDBRestoreDrill(req.Context(), p, d)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Get("/ecosystem/db/dialects", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.DialectCapabilities(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/ecosystem/db/rls-check", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				DataSourceID     string `json:"dataSourceId"`
				SessionTenant    string `json:"sessionTenant"`
				RequestedTenant  string `json:"requestedTenant"`
				ConnectionReused bool   `json:"connectionReused"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.EvaluateTenantRLS(req.Context(), p, body.DataSourceID, body.SessionTenant, body.RequestedTenant, body.ConnectionReused)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		// TPL-08: External Config Sync (Nacos / Apollo)
		r.Get("/ecosystem/external-configs", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListExternalConfigSyncs(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/ecosystem/external-configs", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				ports.ExternalConfigSync
				ConfirmOverwrite bool `json:"confirmOverwrite"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.SyncExternalConfig(req.Context(), p, body.ExternalConfigSync, body.ConfirmOverwrite)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		// RUN-10/11: CRD Check & GitOps Sync
		r.Post("/ecosystem/k8s/crd-check", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				CRDName           string `json:"crdName"`
				ControllerHealthy bool   `json:"controllerHealthy"`
				MutatesClusterCRD bool   `json:"mutatesClusterCrd"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.CheckCRDRelease(req.Context(), p, body.CRDName, body.ControllerHealthy, body.MutatesClusterCRD)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})
		r.Get("/ecosystem/gitops", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListGitOpsSyncStates(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/ecosystem/gitops", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var g ports.GitOpsSyncState
			if err := json.NewDecoder(req.Body).Decode(&g); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.RecordGitOpsSync(req.Context(), p, g)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})

		// GW-04/05: Caddy/Kong Diff & Traffic Policy
		r.Post("/ecosystem/gateway/adapter-diff", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Adapter         string   `json:"adapter"`
				Instance        string   `json:"instance"`
				ProposedDeletes []string `json:"proposedDeletes"`
				AllowedScope    []string `json:"allowedScope"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.CheckGatewayAdapterDiff(req.Context(), p, body.Adapter, body.Instance, body.ProposedDeletes, body.AllowedScope)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})
		r.Post("/ecosystem/gateway/traffic-policy", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Method       string `json:"method"`
				Path         string `json:"path"`
				Retries      int    `json:"retries"`
				RateLimitRPS int    `json:"rateLimitRps"`
				TimeoutMS    int    `json:"timeoutMs"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.EvaluateTrafficPolicy(req.Context(), p, body.Method, body.Path, body.Retries, body.RateLimitRPS, body.TimeoutMS)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		// OPS-09, CI-09, IAM-08, IAM-12
		r.Get("/ecosystem/os-patches", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListOSPatchBatches(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/ecosystem/os-patches", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var b ports.OSPatchBatch
			if err := json.NewDecoder(req.Body).Decode(&b); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.RecordOSPatchBatch(req.Context(), p, b)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})

		r.Get("/ecosystem/runner-quotas", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListRunnerQuotaPools(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/ecosystem/runner-quotas", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var q ports.RunnerQuotaPool
			if err := json.NewDecoder(req.Body).Decode(&q); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertRunnerQuotaPool(req.Context(), p, q)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})
		r.Post("/ecosystem/runner-quotas/{projectId}/admit", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			admitted, reason, err := svc.AdmitRunnerJob(req.Context(), p, chi.URLParam(req, "projectId"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"admitted": admitted, "reason": reason})
		})

		r.Get("/ecosystem/rotations", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListCredentialRotations(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/ecosystem/rotations", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var rot ports.CredentialRotation
			if err := json.NewDecoder(req.Body).Decode(&rot); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertCredentialRotation(req.Context(), p, rot)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})

		r.Post("/ecosystem/audit/export", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ecosystem plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				RetentionDays int `json:"retentionDays"`
			}
			_ = json.NewDecoder(req.Body).Decode(&body)
			archive, err := svc.ExportAuditArchive(req.Context(), p, body.RetentionDays)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, archive)
		})
	})
	return nil
}
