//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/quota"
	"example.com/opsdock/internal/ports"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{&quotaModuleFactory{}}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireQuotaApp)
}

type quotaModuleFactory struct{}

func (f *quotaModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "quota",
		Version:      "1.2.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"quota.control"},
		Permissions:  []string{"quota.read", "quota.write"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "quota-nav", Requires: "quota.control"},
		}},
	}
}
func (f *quotaModuleFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *quotaModuleFactory) New(map[string]any) (kernel.Plugin, error) { return &quotaPlugin{}, nil }

type quotaPlugin struct{}

func (p *quotaPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	qStore, ok := stRaw.(ports.QuotaStore)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement QuotaStore")
	}
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := quota.NewService(qStore, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	if iamStore, ok := stRaw.(ports.EnterpriseIAMStore); ok {
		svc.SetIAMStore(iamStore)
	}
	if err := host.RegisterService("quota.service", svc); err != nil {
		return err
	}
	return host.RegisterService("quota.enforcer", ports.QuotaEnforcer(svc))
}
func (p *quotaPlugin) Start(context.Context) error  { return nil }
func (p *quotaPlugin) Health(context.Context) error { return nil }
func (p *quotaPlugin) Drain(context.Context) error  { return nil }
func (p *quotaPlugin) Stop(context.Context) error   { return nil }

func wireQuotaApp(_ context.Context, app *App) error {
	getSvc := func() (*quota.Service, bool) {
		if !app.Plugins.IsEnabled("quota") {
			return nil, false
		}
		raw, ok := app.Ports.Lookup("quota.service")
		if !ok {
			return nil, false
		}
		return raw.(*quota.Service), true
	}

	app.HTTP.AddRoutes(func(r chi.Router) {
		r.Get("/quotas", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "quota plugin disabled"))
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

		r.Put("/quotas", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "quota plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body ports.ResourceQuota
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

		r.Delete("/quotas/{id}", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "quota plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			if err := svc.DeleteQuota(req.Context(), p, chi.URLParam(req, "id")); err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
		})

		r.Get("/quotas/usage", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "quota plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.Usage(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
	})

	return nil
}
