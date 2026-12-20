//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/edgeauto"
	"example.com/opsdock/internal/ports"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{&edgeautoModuleFactory{}}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireEdgeAutoApp)
}

type edgeautoModuleFactory struct{}

func (f *edgeautoModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "edgeauto",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"edge.nodes", "auto.remediation", "cloud.iac", "cloud.dr", "gateway.multi"},
		Permissions:  []string{"edgeauto.read", "edgeauto.write"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "edgeauto-nav", Requires: "edge.nodes"},
		}},
	}
}
func (f *edgeautoModuleFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *edgeautoModuleFactory) New(map[string]any) (kernel.Plugin, error) { return &edgeautoPlugin{}, nil }

type edgeautoPlugin struct{}

func (p *edgeautoPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	extStore, ok := stRaw.(ports.ExtendedStore)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement ExtendedStore")
	}
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := edgeauto.NewService(extStore, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	return host.RegisterService("edgeauto.service", svc)
}
func (p *edgeautoPlugin) Start(context.Context) error  { return nil }
func (p *edgeautoPlugin) Health(context.Context) error { return nil }
func (p *edgeautoPlugin) Drain(context.Context) error  { return nil }
func (p *edgeautoPlugin) Stop(context.Context) error   { return nil }

func wireEdgeAutoApp(_ context.Context, app *App) error {
	getSvc := func() (*edgeauto.Service, bool) {
		if !app.Plugins.IsEnabled("edgeauto") {
			return nil, false
		}
		raw, ok := app.Ports.Lookup("edgeauto.service")
		if !ok {
			return nil, false
		}
		return raw.(*edgeauto.Service), true
	}

	app.HTTP.AddRoutes(func(r chi.Router) {
		// RUN-13 / PLT-11: Edge Nodes & Rollouts
		r.Get("/p3/edge/nodes", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListEdgeNodes(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/p3/edge/nodes", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var n ports.EdgeNode
			if err := json.NewDecoder(req.Body).Decode(&n); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertEdgeNode(req.Context(), p, n)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})
		r.Post("/p3/edge/nodes/{id}/reconcile", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			res, err := svc.ReconcileEdgeNode(req.Context(), p, chi.URLParam(req, "id"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})
		r.Get("/p3/edge/rollouts", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListEdgeRollouts(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/p3/edge/rollouts", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var er ports.EdgeRollout
			if err := json.NewDecoder(req.Body).Decode(&er); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := svc.CreateEdgeRollout(req.Context(), p, er)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})

		// PLT-10: Auto-Remediation Circuit Breaker
		r.Get("/p3/remediations", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListRemediationRules(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/p3/remediations", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var rule ports.RemediationRule
			if err := json.NewDecoder(req.Body).Decode(&rule); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertRemediationRule(req.Context(), p, rule)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})
		r.Post("/p3/remediations/{id}/trigger", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			res, err := svc.TriggerRemediation(req.Context(), p, chi.URLParam(req, "id"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		// CLD-08: IaC Plan Digest Approval & Destroy Backup Guard
		r.Get("/p3/iac/plans", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListIaCPlans(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/p3/iac/plans", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var pl ports.IaCPlan
			if err := json.NewDecoder(req.Body).Decode(&pl); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := svc.CreateIaCPlan(req.Context(), p, pl)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Post("/p3/iac/plans/{id}/approve", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				ExpectedDigest string `json:"expectedDigest"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.ApproveIaCPlan(req.Context(), p, chi.URLParam(req, "id"), body.ExpectedDigest)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})
		r.Post("/p3/iac/plans/{id}/apply", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				CurrentDigest string `json:"currentDigest"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.ApplyIaCPlan(req.Context(), p, chi.URLParam(req, "id"), body.CurrentDigest)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		// CLD-09: Cross-Region DR Drills
		r.Get("/p3/dr-drills", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListDRDrills(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/p3/dr-drills", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var d ports.DRDrill
			if err := json.NewDecoder(req.Body).Decode(&d); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := svc.RecordDRDrill(req.Context(), p, d)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})

		// GW-09: Multi-Gateway Migration Checker
		r.Post("/p3/gateway/migration-check", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "edgeauto plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				SourceGateway string   `json:"sourceGateway"`
				TargetGateway string   `json:"targetGateway"`
				Policies      []string `json:"policies"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.CheckGatewayMigration(req.Context(), p, body.SourceGateway, body.TargetGateway, body.Policies)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})
	})
	return nil
}
