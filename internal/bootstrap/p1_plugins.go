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
	"example.com/opsdock/internal/modules/access"
	"example.com/opsdock/internal/modules/ci"
	"example.com/opsdock/internal/modules/database"
	"example.com/opsdock/internal/modules/gateway"
	"example.com/opsdock/internal/modules/ops"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/plugins/approval/feishu"
	"example.com/opsdock/plugins/datasource/mysql_ds"
	"example.com/opsdock/plugins/datasource/postgres_ds"
	"example.com/opsdock/plugins/datasource/sqlite_ds"
	deploydocker "example.com/opsdock/plugins/deploy/docker"
	deploypm2 "example.com/opsdock/plugins/deploy/pm2"
	deploysystemd "example.com/opsdock/plugins/deploy/systemd"
	jobshell "example.com/opsdock/plugins/jobs/shell"
	jobssh "example.com/opsdock/plugins/jobs/ssh"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{
			&opsModuleFactory{},
			&databaseModuleFactory{},
			&accessModuleFactory{},
			&gatewayModuleFactory{},
			&ciBuiltinModuleFactory{},
			jobshell.NewFactory(),
			jobssh.NewFactory(),
			deploydocker.NewFactory(),
			deploysystemd.NewFactory(),
			deploypm2.NewFactory(),
			sqlite_ds.NewFactory(),
			postgres_ds.NewFactory(),
			mysql_ds.NewFactory(),
			feishu.NewFactory(),
		}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireP1App)
}

// --- P1 Module Plugin Wrappers (disabled by default in local/m0 profiles; zero FactoryCalls when disabled) ---

type opsModuleFactory struct{}

func (f *opsModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "ops",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"ops.host.read", "ops.host.write", "ops.job.write", "ops.job.execute"},
		Permissions:  []string{"ops.host.read", "ops.host.write", "ops.job.execute"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "ops-hosts-nav", Requires: "ops.host.read"},
		}},
	}
}
func (f *opsModuleFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *opsModuleFactory) New(map[string]any) (kernel.Plugin, error) { return &opsModulePlugin{}, nil }

type opsModulePlugin struct{}

func (p *opsModulePlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	p1Store, ok := stRaw.(ports.P1Store)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement P1Store")
	}
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	mgrRaw, _ := host.LookupService("plugin.manager")
	var mgr *kernel.Manager
	if m, ok := mgrRaw.(*kernel.Manager); ok {
		mgr = m
	}
	svc := ops.NewService(p1Store, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter), mgr)
	return host.RegisterService("ops.service", svc)
}
func (p *opsModulePlugin) Start(context.Context) error  { return nil }
func (p *opsModulePlugin) Health(context.Context) error { return nil }
func (p *opsModulePlugin) Drain(context.Context) error  { return nil }
func (p *opsModulePlugin) Stop(context.Context) error   { return nil }

type databaseModuleFactory struct{}

func (f *databaseModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "database",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"db.datasource.write", "db.query", "db.ticket.create", "db.ticket.execute"},
		Permissions:  []string{"db.query", "db.ticket.execute"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "db-workbench-nav", Requires: "db.query"},
		}},
	}
}
func (f *databaseModuleFactory) ValidateConfig(map[string]any) error { return nil }
func (f *databaseModuleFactory) New(map[string]any) (kernel.Plugin, error) {
	return &databaseModulePlugin{}, nil
}

type databaseModulePlugin struct{}

func (p *databaseModulePlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	p1Store, ok := stRaw.(ports.P1Store)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement P1Store")
	}
	secRaw, _ := host.LookupService("secrets")
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := database.NewService(p1Store, secRaw.(ports.SecretStore), authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	iamStore, _ := stRaw.(ports.EnterpriseIAMStore)
	rbacStore, _ := stRaw.(ports.RbacConsoleStore)
	if iamStore != nil || rbacStore != nil {
		svc.SetIAMStores(iamStore, rbacStore)
	}
	return host.RegisterService("database.service", svc)
}
func (p *databaseModulePlugin) Start(context.Context) error  { return nil }
func (p *databaseModulePlugin) Health(context.Context) error { return nil }
func (p *databaseModulePlugin) Drain(context.Context) error  { return nil }
func (p *databaseModulePlugin) Stop(context.Context) error   { return nil }

type accessModuleFactory struct{}

func (f *accessModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "access",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "scheduler"},
		Capabilities: []string{"access.temp_grant", "access.break_glass"},
		Permissions:  []string{"access.temp_grant"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "access-grants-nav", Requires: "access.temp_grant"},
		}},
	}
}
func (f *accessModuleFactory) ValidateConfig(map[string]any) error { return nil }
func (f *accessModuleFactory) New(map[string]any) (kernel.Plugin, error) {
	return &accessModulePlugin{}, nil
}

type accessModulePlugin struct{}

func (p *accessModulePlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	coreStore := stRaw.(ports.Store)
	p1Store, ok := stRaw.(ports.P1Store)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement P1Store")
	}
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := access.NewService(coreStore, p1Store, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	return host.RegisterService("access.service", svc)
}
func (p *accessModulePlugin) Start(context.Context) error  { return nil }
func (p *accessModulePlugin) Health(context.Context) error { return nil }
func (p *accessModulePlugin) Drain(context.Context) error  { return nil }
func (p *accessModulePlugin) Stop(context.Context) error   { return nil }

type gatewayModuleFactory struct{}

func (f *gatewayModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "gateway",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api"},
		Capabilities: []string{"gateway.read", "gateway.write"},
		Permissions:  []string{"gateway.read", "gateway.write"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "gateway-routes-nav", Requires: "gateway.read"},
		}},
	}
}
func (f *gatewayModuleFactory) ValidateConfig(map[string]any) error { return nil }
func (f *gatewayModuleFactory) New(map[string]any) (kernel.Plugin, error) {
	return &gatewayModulePlugin{}, nil
}

type gatewayModulePlugin struct{}

func (p *gatewayModulePlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	p1Store, ok := stRaw.(ports.P1Store)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement P1Store")
	}
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := gateway.NewService(p1Store, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	return host.RegisterService("gateway.service", svc)
}
func (p *gatewayModulePlugin) Start(context.Context) error  { return nil }
func (p *gatewayModulePlugin) Health(context.Context) error { return nil }
func (p *gatewayModulePlugin) Drain(context.Context) error  { return nil }
func (p *gatewayModulePlugin) Stop(context.Context) error   { return nil }

type ciBuiltinModuleFactory struct{}

func (f *ciBuiltinModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "ci.builtin",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"ci.builtin.run", "release.freeze_window", "release.drift", "catalog.search"},
		Permissions:  []string{"catalog.read"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "ci-pipelines-nav", Requires: "ci.builtin.run"},
		}},
	}
}
func (f *ciBuiltinModuleFactory) ValidateConfig(map[string]any) error { return nil }
func (f *ciBuiltinModuleFactory) New(map[string]any) (kernel.Plugin, error) {
	return &ciBuiltinModulePlugin{}, nil
}

type ciBuiltinModulePlugin struct{}

func (p *ciBuiltinModulePlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	coreStore := stRaw.(ports.Store)
	p1Store, ok := stRaw.(ports.P1Store)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement P1Store")
	}
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := ci.NewService(coreStore, p1Store, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	return host.RegisterService("ci.builtin.service", svc)
}
func (p *ciBuiltinModulePlugin) Start(context.Context) error  { return nil }
func (p *ciBuiltinModulePlugin) Health(context.Context) error { return nil }
func (p *ciBuiltinModulePlugin) Drain(context.Context) error  { return nil }
func (p *ciBuiltinModulePlugin) Stop(context.Context) error   { return nil }

// --- HTTP Routes & Background Expiry Reclaimer ---

func wireP1App(_ context.Context, app *App) error {
	// Background expiry reclaimer across ALL workspaces when access module is enabled on scheduler nodes (IAM-07)
	if raw, ok := app.Ports.Lookup("access.service"); ok && app.Plugins.IsEnabled("access") && app.Config.HasRole("scheduler") {
		accSvc := raw.(*access.Service)
		app.BackgroundLoops = append(app.BackgroundLoops, func(ctx context.Context) {
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					_, _ = accSvc.ReclaimAllExpired(ctx, time.Now().UTC())
				}
			}
		})
	}

	app.HTTP.AddRoutes(func(r chi.Router) {
		// OPS-01..06: Hosts, Job Templates, Controlled Batch Job Runs
		r.Get("/hosts", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ops.service")
			if !ok || !app.Plugins.IsEnabled("ops") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := raw.(*ops.Service).ListHosts(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/hosts", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ops.service")
			if !ok || !app.Plugins.IsEnabled("ops") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var h ports.Host
			if err := json.NewDecoder(req.Body).Decode(&h); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := raw.(*ops.Service).CreateHost(req.Context(), p, h)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Get("/job-templates", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ops.service")
			if !ok || !app.Plugins.IsEnabled("ops") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := raw.(*ops.Service).ListJobTemplates(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/job-templates", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ops.service")
			if !ok || !app.Plugins.IsEnabled("ops") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var jt ports.JobTemplate
			if err := json.NewDecoder(req.Body).Decode(&jt); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := raw.(*ops.Service).CreateJobTemplate(req.Context(), p, jt)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Get("/job-runs", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ops.service")
			if !ok || !app.Plugins.IsEnabled("ops") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := raw.(*ops.Service).ListJobRuns(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/job-runs", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ops.service")
			if !ok || !app.Plugins.IsEnabled("ops") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				TemplateID  string            `json:"templateId"`
				Version     int               `json:"version"`
				TargetHosts []string          `json:"targetHosts"`
				Args        map[string]string `json:"args"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			if body.Version <= 0 {
				body.Version = 1
			}
			run, err := raw.(*ops.Service).RunBatchJob(req.Context(), p, body.TemplateID, body.Version, body.TargetHosts, body.Args)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, run)
		})

		// DB-01..08: DataSources, Read-Only Masked SQL Workbench, Approval-Bound SQL Tickets
		r.Get("/datasources", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("database.service")
			if !ok || !app.Plugins.IsEnabled("database") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "database plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := raw.(*database.Service).ListDataSources(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/datasources", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("database.service")
			if !ok || !app.Plugins.IsEnabled("database") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "database plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var ds ports.DataSource
			if err := json.NewDecoder(req.Body).Decode(&ds); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := raw.(*database.Service).CreateDataSource(req.Context(), p, ds)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Post("/datasources/{id}/query", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("database.service")
			if !ok || !app.Plugins.IsEnabled("database") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "database plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				SQL     string `json:"sql"`
				MaxRows int    `json:"maxRows"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := raw.(*database.Service).QueryReadOnly(req.Context(), p, chi.URLParam(req, "id"), body.SQL, body.MaxRows)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})
		r.Get("/sql-tickets", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("database.service")
			if !ok || !app.Plugins.IsEnabled("database") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "database plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := raw.(*database.Service).ListSQLTickets(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/sql-tickets", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("database.service")
			if !ok || !app.Plugins.IsEnabled("database") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "database plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				DataSourceID string `json:"dataSourceId"`
				SQLText      string `json:"sqlText"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			t, err := raw.(*database.Service).SubmitSQLTicket(req.Context(), p, body.DataSourceID, body.SQLText)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, t)
		})
		r.Post("/sql-tickets/{id}/approve-execute", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("database.service")
			if !ok || !app.Plugins.IsEnabled("database") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "database plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			t, err := raw.(*database.Service).ApproveAndExecuteSQLTicket(req.Context(), p, chi.URLParam(req, "id"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, t)
		})

		// IAM-07, IAM-10: Temporary Grants & Break-Glass
		r.Get("/temp-grants", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("access.service")
			if !ok || !app.Plugins.IsEnabled("access") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "access plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := raw.(*access.Service).List(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/temp-grants", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("access.service")
			if !ok || !app.Plugins.IsEnabled("access") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "access plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var in access.GrantInput
			if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			g, err := raw.(*access.Service).Grant(req.Context(), p, in)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, g)
		})
		r.Post("/temp-grants/{id}/revoke", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("access.service")
			if !ok || !app.Plugins.IsEnabled("access") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "access plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			if err := raw.(*access.Service).Revoke(req.Context(), p, chi.URLParam(req, "id")); err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"status": "revoked"})
		})
		r.Post("/temp-grants/reclaim", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("access.service")
			if !ok || !app.Plugins.IsEnabled("access") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "access plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			if !p.IsAdmin {
				if err := kernel.EnforceAuthz(req.Context(), app.Authz, kernel.AuthzRequest{
					Principal: p, WorkspaceID: p.WorkspaceID, Action: "access.temp_grant", Resource: "temp_grant",
				}); err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
			}
			n, err := raw.(*access.Service).ReclaimExpired(req.Context(), p.WorkspaceID, time.Now().UTC())
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"reclaimed": n})
		})

		// GW-01..03, REL-08: Gateway Domains, Routes, Canary Weights, NGINX Preview
		r.Get("/gateway/domains", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("gateway.service")
			if !ok || !app.Plugins.IsEnabled("gateway") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gateway plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := raw.(*gateway.Service).ListDomains(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/gateway/domains", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("gateway.service")
			if !ok || !app.Plugins.IsEnabled("gateway") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gateway plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var d ports.GatewayDomain
			if err := json.NewDecoder(req.Body).Decode(&d); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := raw.(*gateway.Service).CreateDomain(req.Context(), p, d)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Get("/gateway/routes", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("gateway.service")
			if !ok || !app.Plugins.IsEnabled("gateway") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gateway plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := raw.(*gateway.Service).ListRoutes(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/gateway/routes", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("gateway.service")
			if !ok || !app.Plugins.IsEnabled("gateway") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gateway plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var rt ports.GatewayRoute
			if err := json.NewDecoder(req.Body).Decode(&rt); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := raw.(*gateway.Service).CreateRoute(req.Context(), p, rt)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Get("/gateway/nginx-preview", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("gateway.service")
			if !ok || !app.Plugins.IsEnabled("gateway") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "gateway plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			cfg, err := raw.(*gateway.Service).RenderNginxConfig(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"nginxConf": cfg})
		})

		// CI-04..07, REL-09, REL-10, CAT-06: Built-in CI, Freeze Windows, Drift Detection, Global Search
		r.Get("/pipelines", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ci.builtin.service")
			if !ok || !app.Plugins.IsEnabled("ci.builtin") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ci.builtin plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := raw.(*ci.Service).ListPipelines(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/pipelines", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ci.builtin.service")
			if !ok || !app.Plugins.IsEnabled("ci.builtin") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ci.builtin plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var pl ports.CIPipeline
			if err := json.NewDecoder(req.Body).Decode(&pl); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := raw.(*ci.Service).CreatePipeline(req.Context(), p, pl)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Post("/pipelines/{id}/runs", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ci.builtin.service")
			if !ok || !app.Plugins.IsEnabled("ci.builtin") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ci.builtin plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				CommitSHA string `json:"commitSha"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			run, err := raw.(*ci.Service).TriggerRun(req.Context(), p, chi.URLParam(req, "id"), body.CommitSHA)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, run)
		})
		r.Get("/pipelines/{id}/runs", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ci.builtin.service")
			if !ok || !app.Plugins.IsEnabled("ci.builtin") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ci.builtin plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := raw.(*ci.Service).ListRuns(req.Context(), p, chi.URLParam(req, "id"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/change-windows", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ci.builtin.service")
			if !ok || !app.Plugins.IsEnabled("ci.builtin") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ci.builtin plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var cw ports.ChangeWindow
			if err := json.NewDecoder(req.Body).Decode(&cw); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := raw.(*ci.Service).CreateChangeWindow(req.Context(), p, cw)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Get("/change-windows/check", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ci.builtin.service")
			if !ok || !app.Plugins.IsEnabled("ci.builtin") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ci.builtin plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			env := req.URL.Query().Get("environment")
			frozen, reason, err := raw.(*ci.Service).CheckFreezeWindow(req.Context(), p.WorkspaceID, env, time.Now().UTC())
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"frozen": frozen, "reason": reason})
		})
		r.Post("/drift/{targetId}", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ci.builtin.service")
			if !ok || !app.Plugins.IsEnabled("ci.builtin") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ci.builtin plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Expected map[string]string `json:"expected"`
			}
			_ = json.NewDecoder(req.Body).Decode(&body)
			dc, err := raw.(*ci.Service).DetectDrift(req.Context(), p, chi.URLParam(req, "targetId"), body.Expected)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, dc)
		})
		r.Get("/search", func(w http.ResponseWriter, req *http.Request) {
			raw, ok := app.Ports.Lookup("ci.builtin.service")
			if !ok || !app.Plugins.IsEnabled("ci.builtin") {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "ci.builtin plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := raw.(*ci.Service).GlobalSearch(req.Context(), p, req.URL.Query().Get("q"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
	})
	return nil
}
