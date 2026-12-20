//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/governance"
	"example.com/opsdock/internal/ports"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{&governanceModuleFactory{}}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireGovernanceApp)
}

type governanceModuleFactory struct{}

func (f *governanceModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "governance",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "scheduler"},
		Capabilities: []string{"governance.topology", "governance.policies", "governance.alerts", "governance.metrics"},
		Permissions:  []string{"catalog.read", "catalog.write", "approval.read", "release.execute"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "governance-nav", Requires: "governance.topology"},
		}},
	}
}
func (f *governanceModuleFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *governanceModuleFactory) New(map[string]any) (kernel.Plugin, error) { return &governancePlugin{}, nil }

type governancePlugin struct{}

func (p *governancePlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	coreStore := stRaw.(ports.Store)
	govStore, ok := stRaw.(ports.GovernanceStore)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement GovernanceStore")
	}
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	mgrRaw, _ := host.LookupService("plugin.manager")
	var mgr *kernel.Manager
	if m, ok := mgrRaw.(*kernel.Manager); ok {
		mgr = m
	}
	svc := governance.NewService(coreStore, govStore, authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter), mgr, host.Config())
	return host.RegisterService("governance.service", svc)
}
func (p *governancePlugin) Start(context.Context) error  { return nil }
func (p *governancePlugin) Health(context.Context) error { return nil }
func (p *governancePlugin) Drain(context.Context) error  { return nil }
func (p *governancePlugin) Stop(context.Context) error   { return nil }

func wireGovernanceApp(_ context.Context, app *App) error {
	getSvc := func() (*governance.Service, bool) {
		if !app.Plugins.IsEnabled("governance") {
			return nil, false
		}
		raw, ok := app.Ports.Lookup("governance.service")
		if !ok {
			return nil, false
		}
		return raw.(*governance.Service), true
	}

	app.HTTP.AddRoutes(func(r chi.Router) {
		// CAT-05: Resource Relations & Blast-Radius Impact Analysis
		r.Get("/topology/relations", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListRelations(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/topology/relations", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var rel ports.ResourceRelation
			if err := json.NewDecoder(req.Body).Decode(&rel); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := svc.AddRelation(req.Context(), p, rel)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Get("/topology/impact", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			rep, err := svc.AnalyzeImpact(req.Context(), p, req.URL.Query().Get("kind"), req.URL.Query().Get("id"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, rep)
		})

		// IAM-09: Multi-Stage Approval Policies & Countersign Votes
		r.Get("/approval-policies", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListApprovalPolicies(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/approval-policies", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var pol ports.ApprovalPolicy
			if err := json.NewDecoder(req.Body).Decode(&pol); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := svc.CreateApprovalPolicy(req.Context(), p, pol)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})
		r.Post("/approval-policies/evaluate", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Environment string `json:"environment"`
				ServiceTier string `json:"serviceTier"`
				Action      string `json:"action"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			ev, err := svc.EvaluatePolicy(req.Context(), p, body.Environment, body.ServiceTier, body.Action)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, ev)
		})
		r.Post("/approvals/{id}/votes", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				ApplicantID       string `json:"applicantId"`
				Decision          string `json:"decision"`
				Comment           string `json:"comment"`
				RequiredApprovals int    `json:"requiredApprovals"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			votes, quorum, err := svc.CastApprovalVote(req.Context(), p, chi.URLParam(req, "id"), body.ApplicantID, body.Decision, body.Comment, body.RequiredApprovals)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"votes": votes, "quorumReached": quorum})
		})

		// OBS-05: Alert Aggregation, Dedup & Maintenance Silences
		r.Get("/alerts", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListAlerts(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/alerts/webhook", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var alert ports.AlertIncident
			if err := json.NewDecoder(req.Body).Decode(&alert); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.IngestAlert(req.Context(), p, alert)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, saved)
		})
		r.Post("/alerts/{id}/ack", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			if err := svc.AckAlert(req.Context(), p, chi.URLParam(req, "id")); err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"status": "acked"})
		})
		r.Get("/alerts/silences", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListSilences(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/alerts/silences", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var sil ports.AlertSilence
			if err := json.NewDecoder(req.Body).Decode(&sil); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := svc.CreateSilence(req.Context(), p, sil)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})

		// PLT-05: Platform Self-Monitoring Metrics
		r.Get("/admin/platform-metrics", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			m, err := svc.GetPlatformMetrics(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, m)
		})

		// RUN-03: Workload Scale & Restart with HPA Conflict Guard
		r.Post("/workloads/{targetId}/scale", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				Replicas int `json:"replicas"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			out, err := svc.ScaleWorkload(req.Context(), p, chi.URLParam(req, "targetId"), body.Replicas)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, out)
		})
		r.Post("/workloads/{targetId}/restart", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "governance plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			out, err := svc.RestartWorkload(req.Context(), p, chi.URLParam(req, "targetId"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, out)
		})
	})
	return nil
}
