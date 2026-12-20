//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/insights"
	"example.com/opsdock/internal/ports"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{
			&insightsModuleFactory{},
		}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireInsightsApp)
}

type insightsModuleFactory struct{}

func (f *insightsModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "insights",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"insights.dora", "insights.trains", "insights.multiarch", "db.redis.read"},
		Permissions:  []string{"release.read", "release.submit", "db.query"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "insights-nav", Requires: "insights.dora"},
		}},
	}
}
func (f *insightsModuleFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *insightsModuleFactory) New(map[string]any) (kernel.Plugin, error) { return &insightsPlugin{}, nil }

type insightsPlugin struct{}

func (p *insightsPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	coreStore := stRaw.(ports.Store)
	p2Store, ok := stRaw.(ports.P2Store)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement P2Store")
	}
	secRaw, _ := host.LookupService("secrets")
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := insights.NewService(coreStore, p2Store, secRaw.(ports.SecretStore), authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	return host.RegisterService("insights.service", svc)
}
func (p *insightsPlugin) Start(context.Context) error  { return nil }
func (p *insightsPlugin) Health(context.Context) error { return nil }
func (p *insightsPlugin) Drain(context.Context) error  { return nil }
func (p *insightsPlugin) Stop(context.Context) error   { return nil }

func wireInsightsApp(_ context.Context, app *App) error {
	getSvc := func() (*insights.Service, bool) {
		if !app.Plugins.IsEnabled("insights") {
			return nil, false
		}
		raw, ok := app.Ports.Lookup("insights.service")
		if !ok {
			return nil, false
		}
		return raw.(*insights.Service), true
	}

	app.HTTP.AddRoutes(func(r chi.Router) {
		// REL-12: DORA Release Quality Analytics
		r.Get("/insights/dora", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "insights plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			rep, err := svc.ComputeDORAMetrics(req.Context(), p, req.URL.Query().Get("environment"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, rep)
		})

		// REL-11: Release Trains
		r.Get("/release-trains", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "insights plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListReleaseTrains(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/release-trains", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "insights plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var rt ports.ReleaseTrain
			if err := json.NewDecoder(req.Body).Decode(&rt); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := svc.CreateReleaseTrain(req.Context(), p, rt)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})

		// CI-08: Multi-Arch Compatibility Check
		r.Post("/multiarch/check", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "insights plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				TargetID      string   `json:"targetId"`
				ArtifactArchs []string `json:"artifactArchs"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.CheckMultiArch(req.Context(), p, body.TargetID, body.ArtifactArchs)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		// DB-12: Redis Sources & Controlled Read-Only Execution
		r.Get("/redis-sources", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "insights plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListRedisSources(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/redis-sources", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "insights plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var rs ports.RedisSource
			if err := json.NewDecoder(req.Body).Decode(&rs); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := svc.CreateRedisSource(req.Context(), p, rs)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Post("/redis-sources/{id}/exec", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "insights plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.ExecRedisReadOnly(req.Context(), p, chi.URLParam(req, "id"), body.Command, body.Args)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})
	})
	return nil
}
