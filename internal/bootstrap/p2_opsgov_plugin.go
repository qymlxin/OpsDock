//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/database"
	"example.com/opsdock/internal/modules/ops"
	"example.com/opsdock/internal/modules/opsgov"
	"example.com/opsdock/internal/ports"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{&opsgovModuleFactory{}}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireOpsGovApp)
}

type opsgovModuleFactory struct{}

func (f *opsgovModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "opsgov",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "worker", "scheduler"},
		Capabilities: []string{"opsgov.lifecycle", "opsgov.ephemeral", "opsgov.cron", "opsgov.files", "opsgov.db_diag", "opsgov.api_contracts", "opsgov.k8s_maint"},
		Permissions:  []string{"opsgov.read", "opsgov.write"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "opsgov-nav", Requires: "opsgov.lifecycle"},
		}},
	}
}
func (f *opsgovModuleFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *opsgovModuleFactory) New(map[string]any) (kernel.Plugin, error) { return &opsgovPlugin{}, nil }

type opsgovPlugin struct{}

func (p *opsgovPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	extStore, ok := stRaw.(ports.ExtendedStore)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement ExtendedStore")
	}
	p1Store, _ := stRaw.(ports.P1Store)
	govStore, _ := stRaw.(ports.GovernanceStore)
	secRaw, _ := host.LookupService("secrets")
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")

	sqlLookup := func(engine string) (ports.SQLDriverExecutor, bool) {
		raw, ok := host.LookupService("database.service")
		if !ok {
			return nil, false
		}
		return raw.(*database.Service).Driver(engine)
	}
	jobLookup := func(id string) (ports.JobExecutor, bool) {
		raw, ok := host.LookupService("ops.service")
		if !ok {
			return nil, false
		}
		return raw.(*ops.Service).Executor(id)
	}

	svc := opsgov.NewService(extStore, p1Store, govStore, secRaw.(ports.SecretStore), authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter), sqlLookup, jobLookup)
	return host.RegisterService("opsgov.service", svc)
}
func (p *opsgovPlugin) Start(context.Context) error  { return nil }
func (p *opsgovPlugin) Health(context.Context) error { return nil }
func (p *opsgovPlugin) Drain(context.Context) error  { return nil }
func (p *opsgovPlugin) Stop(context.Context) error   { return nil }

func wireOpsGovApp(_ context.Context, app *App) error {
	getSvc := func() (*opsgov.Service, bool) {
		if !app.Plugins.IsEnabled("opsgov") {
			return nil, false
		}
		raw, ok := app.Ports.Lookup("opsgov.service")
		if !ok {
			return nil, false
		}
		return raw.(*opsgov.Service), true
	}

	if app.Config.HasRole("scheduler") && app.Plugins.IsEnabled("opsgov") {
		app.BackgroundLoops = append(app.BackgroundLoops, func(ctx context.Context) {
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case now := <-ticker.C:
					if svc, ok := getSvc(); ok {
						_, _ = svc.RunScheduledJobsOnce(ctx, now.UTC())
					}
				}
			}
		})
	}

	app.HTTP.AddRoutes(func(r chi.Router) {
		// CAT-07: Service Lifecycles & Traffic-Guarded Decommission
		r.Get("/opsgov/lifecycles", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListServiceLifecycles(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/opsgov/lifecycles", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var sl ports.ServiceLifecycle
			if err := json.NewDecoder(req.Body).Decode(&sl); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertServiceLifecycle(req.Context(), p, sl)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})
		r.Post("/opsgov/lifecycles/{serviceId}/decommission", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			res, err := svc.DecommissionService(req.Context(), p, chi.URLParam(req, "serviceId"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		// CAT-08: Ephemeral Envs
		r.Get("/opsgov/ephemeral-envs", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListEphemeralEnvs(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/opsgov/ephemeral-envs", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var env ports.EphemeralEnv
			if err := json.NewDecoder(req.Body).Decode(&env); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := svc.CreateEphemeralEnv(req.Context(), p, env)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Post("/opsgov/ephemeral-envs/{id}/reclaim", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			if err := svc.ReclaimEphemeralEnv(req.Context(), p, chi.URLParam(req, "id")); err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"status": "reclaimed"})
		})

		// OPS-07: Controlled Scheduled Jobs
		r.Get("/opsgov/scheduled-jobs", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListScheduledJobs(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/opsgov/scheduled-jobs", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var j ports.ScheduledJob
			if err := json.NewDecoder(req.Body).Decode(&j); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertScheduledJob(req.Context(), p, j)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})
		r.Post("/opsgov/scheduled-jobs/{id}/missed", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			res, err := svc.ReportMissedScheduledJob(req.Context(), p, chi.URLParam(req, "id"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		// OPS-08: Controlled File Distribution
		r.Get("/opsgov/file-distributions", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListFileDistributions(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/opsgov/file-distributions", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				TargetHost string `json:"targetHost"`
				DestPath   string `json:"destPath"`
				Content    string `json:"content"`
				Executor   string `json:"executor"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.DistributeFile(req.Context(), p, body.TargetHost, body.DestPath, body.Content, body.Executor)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, res)
		})

		// DB-09: Live DB Diagnostics & 2-Step Session Kill
		r.Get("/opsgov/db-diagnostics/{dataSourceId}", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			rep, err := svc.InspectDBSessions(req.Context(), p, chi.URLParam(req, "dataSourceId"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, rep)
		})
		r.Post("/opsgov/db-diagnostics/{dataSourceId}/terminate", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				SessionID        string `json:"sessionId"`
				ConfirmSessionID string `json:"confirmSessionId"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.TerminateDBSession(req.Context(), p, chi.URLParam(req, "dataSourceId"), body.SessionID, body.ConfirmSessionID)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		// GW-06: API Contracts & Breaking Change Guard
		r.Get("/opsgov/api-contracts", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListAPIContracts(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/opsgov/api-contracts", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var c ports.APIContract
			if err := json.NewDecoder(req.Body).Decode(&c); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := svc.PublishAPIContract(req.Context(), p, c)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})

		// GW-08: Third-Party API Dependencies
		r.Get("/opsgov/third-party-apis", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListThirdPartyAPIs(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/opsgov/third-party-apis", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var api ports.ThirdPartyAPI
			if err := json.NewDecoder(req.Body).Decode(&api); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertThirdPartyAPI(req.Context(), p, api)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})

		// RUN-09 / RUN-12: Helm Snapshot Diff & Node Maintenance Check
		r.Post("/opsgov/helm/diff", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Chart      string   `json:"chart"`
				Version    string   `json:"version"`
				ValuesYAML string   `json:"valuesYaml"`
				Hooks      []string `json:"hooks"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.RenderHelmSnapshotDiff(req.Context(), p, body.Chart, body.Version, body.ValuesYAML, body.Hooks)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})
		r.Post("/opsgov/k8s/node-maintenance", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "opsgov plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				NodeName  string                    `json:"nodeName"`
				Workloads []opsgov.NodeWorkloadSpec `json:"workloads"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.CheckNodeMaintenance(req.Context(), p, body.NodeName, body.Workloads)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})
	})
	return nil
}
