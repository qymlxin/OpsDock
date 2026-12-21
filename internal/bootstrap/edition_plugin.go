package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/edition"
	"example.com/opsdock/internal/ports"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{&editionModuleFactory{}}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireEditionApp)
}

type editionModuleFactory struct{}

func (f *editionModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "edition",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api"},
		Capabilities: []string{"edition.control", "system.readiness"},
		Permissions:  []string{"admin.edition.read", "admin.edition.write"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "edition-nav", Requires: "edition.control"},
		}},
	}
}
func (f *editionModuleFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *editionModuleFactory) New(map[string]any) (kernel.Plugin, error) { return &editionPlugin{}, nil }

type editionPlugin struct{}

func (p *editionPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	edStore, ok := stRaw.(ports.EditionStore)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement EditionStore")
	}
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	mgrRaw, _ := host.LookupService("plugin.manager")
	mgr, _ := mgrRaw.(*kernel.Manager)
	cfgEd := host.Config().Edition
	svc := edition.NewService(edStore, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter), mgr, cfgEd)
	if iamStore, ok := stRaw.(ports.EnterpriseIAMStore); ok {
		svc.SetIAMStore(iamStore)
	}
	return host.RegisterService("edition.service", svc)
}
func (p *editionPlugin) Start(context.Context) error  { return nil }
func (p *editionPlugin) Health(context.Context) error { return nil }
func (p *editionPlugin) Drain(context.Context) error  { return nil }
func (p *editionPlugin) Stop(context.Context) error   { return nil }

func wireEditionApp(ctx context.Context, app *App) error {
	if app.Plugins.IsEnabled("edition") {
		if raw, ok := app.Ports.Lookup("edition.service"); ok {
			svc := raw.(*edition.Service)
			_, _ = svc.EnsureInitialized(ctx)
			app.Caps.SetFeatureFilter(svc)
			app.HTTP.SetFeatureFilter(svc)
		}
	}

	getSvc := func() (*edition.Service, bool) {
		if !app.Plugins.IsEnabled("edition") {
			return nil, false
		}
		raw, ok := app.Ports.Lookup("edition.service")
		if !ok {
			return nil, false
		}
		return raw.(*edition.Service), true
	}

	app.HTTP.AddRoutes(func(r chi.Router) {
		r.Get("/edition", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edition plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			sum, err := svc.GetSummary(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, sum)
		})

		r.Put("/edition/active", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edition plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Edition string `json:"edition"`
				Reason  string `json:"reason"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			st, err := svc.SwitchEdition(req.Context(), p, body.Edition, body.Reason)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, st)
		})

		r.Put("/edition/features/{key}/override", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edition plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			key := chi.URLParam(req, "key")
			var body struct {
				State  string `json:"state"`
				Reason string `json:"reason"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			st, err := svc.SetFeatureOverride(req.Context(), p, key, body.State, body.Reason)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, st)
		})

		r.Put("/edition/manifest", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edition plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Items []ports.FeatureCatalogItem `json:"items"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			st, err := svc.ApplyManifest(req.Context(), p, body.Items)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, st)
		})

		r.Get("/system/readiness-report", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edition plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			dbOK := app.Store.Ping(req.Context()) == nil
			rec, _ := app.Store.IsRecoveryMode(req.Context())
			diags := app.Plugins.Statuses(req.Context())
			started, failed := 0, 0
			for _, d := range diags {
				if d.State == kernel.StateStarted {
					started++
				} else if d.State == kernel.StateFailed {
					failed++
				}
			}
			rep, err := svc.BuildReadinessReport(req.Context(), p, edition.ReadinessInput{
				Profile:         app.Config.Profile,
				StorageDriver:   app.Config.Storage.Driver,
				IdentityMode:    app.Config.Identity.Provider,
				RateLimitPerMin: app.Config.HTTP.RateLimitPerMin,
				RecoveryMode:    rec,
				StartedPlugins:  started,
				FailedPlugins:   failed,
				DBHealthy:       dbOK,
			})
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, rep)
		})

		// --- v1.1.0 Workspace-Scoped Edition Overrides & Unified System Settings Self-Check ---
		r.Get("/edition/workspaces", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edition plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListWorkspaceOverrides(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})

		r.Put("/edition/workspaces/{ws}", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edition plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body ports.WorkspaceEditionOverride
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			body.WorkspaceID = chi.URLParam(req, "ws")
			ov, err := svc.UpsertWorkspaceOverride(req.Context(), p, body)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, ov)
		})

		r.Delete("/edition/workspaces/{ws}", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edition plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			if err := svc.DeleteWorkspaceOverride(req.Context(), p, chi.URLParam(req, "ws")); err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
		})

		r.Get("/system/settings/check", func(w http.ResponseWriter, req *http.Request) {
			p, _ := kernel.PrincipalFromContext(req.Context())
			if err := kernel.EnforceAuthz(req.Context(), app.Authz, kernel.AuthzRequest{
				Principal:   p,
				WorkspaceID: p.WorkspaceID,
				Action:      "admin.edition.read",
			}); err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			dbOK := app.Store.Ping(req.Context()) == nil
			activeEd := app.Config.Edition
			if svc, ok := getSvc(); ok {
				activeEd = svc.EffectiveEditionForWorkspace(req.Context(), p.WorkspaceID)
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{
				"version":          kernel.Version,
				"profile":          app.Config.Profile,
				"edition":          activeEd,
				"workspaceId":      p.WorkspaceID,
				"storageDriver":    app.Config.Storage.Driver,
				"dbHealthy":        dbOK,
				"identityProvider": app.Config.Identity.Provider,
				"enabledPlugins":   len(app.Config.Plugins.Enabled),
				"extraPlugins":     app.Config.Plugins.Extra,
				"disabledPlugins":  app.Config.Plugins.Disable,
				"authzCache":       app.Authz.Stats(),
			})
		})
	})
	return nil
}
