//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/rbacconsole"
	"example.com/opsdock/internal/ports"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{&rbacConsoleModuleFactory{}}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireRbacConsoleApp)
}

type rbacConsoleModuleFactory struct{}

func (f *rbacConsoleModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "rbacconsole",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api"},
		Capabilities: []string{"rbac.matrix", "console.audited"},
		Permissions:  []string{"rbac.read", "rbac.write", "console.exec"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "rbacconsole-nav", Requires: "rbac.matrix"},
		}},
	}
}
func (f *rbacConsoleModuleFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *rbacConsoleModuleFactory) New(map[string]any) (kernel.Plugin, error) { return &rbacConsolePlugin{}, nil }

type rbacConsolePlugin struct{}

func (p *rbacConsolePlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	coreStore := stRaw.(ports.Store)
	rcStore, ok := stRaw.(ports.RbacConsoleStore)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement RbacConsoleStore")
	}
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := rbacconsole.NewService(coreStore, rcStore, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	return host.RegisterService("rbacconsole.service", svc)
}
func (p *rbacConsolePlugin) Start(context.Context) error  { return nil }
func (p *rbacConsolePlugin) Health(context.Context) error { return nil }
func (p *rbacConsolePlugin) Drain(context.Context) error  { return nil }
func (p *rbacConsolePlugin) Stop(context.Context) error   { return nil }

func wireRbacConsoleApp(_ context.Context, app *App) error {
	getSvc := func() (*rbacconsole.Service, bool) {
		if !app.Plugins.IsEnabled("rbacconsole") {
			return nil, false
		}
		raw, ok := app.Ports.Lookup("rbacconsole.service")
		if !ok {
			return nil, false
		}
		return raw.(*rbacconsole.Service), true
	}

	app.HTTP.AddRoutes(func(r chi.Router) {
		r.Get("/rbac/roles", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "rbacconsole plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListRoles(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})

		r.Post("/rbac/roles", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "rbacconsole plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Name        string   `json:"name"`
				Description string   `json:"description"`
				Actions     []string `json:"actions"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			role, err := svc.UpsertRole(req.Context(), p, body.Name, body.Description, body.Actions)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, role)
		})

		r.Get("/rbac/bindings", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "rbacconsole plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListBindings(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})

		r.Post("/rbac/bindings", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "rbacconsole plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Subject   string `json:"subject"`
				RoleID    string `json:"roleId"`
				ProjectID string `json:"projectId"`
				TargetID  string `json:"targetId"`
				Effect    string `json:"effect"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			b, err := svc.CreateBinding(req.Context(), p, body.Subject, body.RoleID, body.ProjectID, body.TargetID, body.Effect)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, b)
		})

		r.Delete("/rbac/bindings/{id}", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "rbacconsole plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			if err := svc.DeleteBinding(req.Context(), p, chi.URLParam(req, "id")); err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
		})

		r.Post("/rbac/check", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "rbacconsole plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Subject   string `json:"subject"`
				ProjectID string `json:"projectId"`
				TargetID  string `json:"targetId"`
				Action    string `json:"action"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			res, err := svc.SimulatePermission(req.Context(), p, body.Subject, body.ProjectID, body.TargetID, body.Action)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		r.Get("/console/sessions", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "rbacconsole plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListSessions(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})

		r.Post("/console/sessions", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "rbacconsole plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				TargetID string `json:"targetId"`
				Reason   string `json:"reason"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			sess, err := svc.CreateSession(req.Context(), p, body.TargetID, body.Reason)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, sess)
		})

		r.Post("/console/sessions/{id}/exec", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "rbacconsole plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Command string `json:"command"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid json"))
				return
			}
			entry, err := svc.ExecCommand(req.Context(), p, chi.URLParam(req, "id"), body.Command)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, entry)
		})

		r.Get("/console/sessions/{id}/transcript", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "rbacconsole plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListTranscripts(req.Context(), p, chi.URLParam(req, "id"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
	})
	return nil
}
