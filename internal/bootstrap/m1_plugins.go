//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/approvals"
	"example.com/opsdock/internal/modules/materials"
	"example.com/opsdock/internal/modules/releases"
	"example.com/opsdock/internal/modules/templates"
	"example.com/opsdock/internal/ports"
	approvalsandbox "example.com/opsdock/plugins/approval/sandbox"
	"example.com/opsdock/plugins/deploy/sandbox"
	"example.com/opsdock/plugins/materials/dbmigration"
	"example.com/opsdock/plugins/materials/model"
	"example.com/opsdock/plugins/materials/templatedocker"
	"example.com/opsdock/plugins/materials/templatek8s"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{
			&templatesPluginFactory{},
			&approvalsPluginFactory{},
			&releasesPluginFactory{},
			templatek8s.NewFactory(),
			templatedocker.NewFactory(),
			model.NewFactory(),
			dbmigration.NewFactory(),
			sandbox.NewFactory(),
			approvalsandbox.NewFactory(),
		}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireM1App)
}

// --- templates module wrapper ---
type templatesPluginFactory struct{}

func (f *templatesPluginFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID: "templates", Version: "1.0.0", Contract: kernel.PluginContractV1, Kind: kernel.KindModule,
		Requires: []string{"materials"}, Roles: []string{"api", "scheduler", "worker"},
		Capabilities: []string{"template.read", "template.write"},
	}
}
func (f *templatesPluginFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *templatesPluginFactory) New(map[string]any) (kernel.Plugin, error) { return &templatesPlugin{}, nil }

type templatesPlugin struct{}

func (p *templatesPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	s, _ := host.LookupService("store")
	az, _ := host.LookupService("authz")
	au, _ := host.LookupService("audit")
	return host.RegisterService("templates.service", templates.NewService(s.(ports.Store), az.(kernel.Authorizer), au.(ports.AuditWriter)))
}
func (p *templatesPlugin) Start(context.Context) error  { return nil }
func (p *templatesPlugin) Health(context.Context) error { return nil }
func (p *templatesPlugin) Drain(context.Context) error  { return nil }
func (p *templatesPlugin) Stop(context.Context) error   { return nil }

// --- approvals module wrapper ---
type approvalsPluginFactory struct{}

func (f *approvalsPluginFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID: "approvals", Version: "1.0.0", Contract: kernel.PluginContractV1, Kind: kernel.KindModule,
		Roles:        []string{"api", "scheduler", "worker"},
		Capabilities: []string{"approval.read", "approval.decide"},
	}
}
func (f *approvalsPluginFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *approvalsPluginFactory) New(map[string]any) (kernel.Plugin, error) { return &approvalsPlugin{}, nil }

type approvalsPlugin struct{}

func (p *approvalsPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	s, _ := host.LookupService("store")
	az, _ := host.LookupService("authz")
	au, _ := host.LookupService("audit")
	m, _ := host.LookupService("plugin.manager")
	return host.RegisterService("approvals.service", approvals.NewService(s.(ports.Store), az.(kernel.Authorizer), au.(ports.AuditWriter), m.(*kernel.Manager)))
}
func (p *approvalsPlugin) Start(context.Context) error  { return nil }
func (p *approvalsPlugin) Health(context.Context) error { return nil }
func (p *approvalsPlugin) Drain(context.Context) error  { return nil }
func (p *approvalsPlugin) Stop(context.Context) error   { return nil }

// --- releases module wrapper ---
type releasesPluginFactory struct{}

func (f *releasesPluginFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID: "releases", Version: "1.0.0", Contract: kernel.PluginContractV1, Kind: kernel.KindModule,
		Requires:     []string{"catalog", "materials", "templates"},
		Roles:        []string{"api", "scheduler", "worker"},
		Capabilities: []string{"release.read", "release.preview", "release.submit", "release.execute", "release.rollback"},
	}
}
func (f *releasesPluginFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *releasesPluginFactory) New(map[string]any) (kernel.Plugin, error) { return &releasesPlugin{}, nil }

type releasesPlugin struct{}

func (p *releasesPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	s, _ := host.LookupService("store")
	az, _ := host.LookupService("authz")
	au, _ := host.LookupService("audit")
	m, _ := host.LookupService("plugin.manager")
	ms, _ := host.LookupService("materials.service")
	var apprSvc *approvals.Service
	if a, ok := host.LookupService("approvals.service"); ok {
		apprSvc = a.(*approvals.Service)
	}
	cfg := host.Config()
	return host.RegisterService("releases.service", releases.NewService(
		s.(ports.Store), az.(kernel.Authorizer), au.(ports.AuditWriter),
		m.(*kernel.Manager), ms.(*materials.Service), apprSvc,
		cfg.Cluster.NodeID, cfg.Cluster.NetworkZone,
	))
}
func (p *releasesPlugin) Start(context.Context) error  { return nil }
func (p *releasesPlugin) Health(context.Context) error { return nil }
func (p *releasesPlugin) Drain(context.Context) error  { return nil }
func (p *releasesPlugin) Stop(context.Context) error   { return nil }

// wireM1App connects M1 routes, scheduler loop, and worker loop onto App.
func wireM1App(_ context.Context, app *App) error {
	var tplSvc *templates.Service
	if v, ok := app.Ports.Lookup("templates.service"); ok {
		tplSvc = v.(*templates.Service)
	}
	var apprSvc *approvals.Service
	if v, ok := app.Ports.Lookup("approvals.service"); ok {
		apprSvc = v.(*approvals.Service)
	}
	var relSvc *releases.Service
	if v, ok := app.Ports.Lookup("releases.service"); ok {
		relSvc = v.(*releases.Service)
	}

	app.HTTP.AddRoutes(func(r chi.Router) {
		if tplSvc != nil {
			r.Get("/templates", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				list, err := tplSvc.ListTemplates(req.Context(), p, p.WorkspaceID)
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusOK, map[string]any{"templates": list})
			})
			r.Post("/templates", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				var body ports.ServiceTemplate
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
					return
				}
				res, err := tplSvc.CreateTemplate(req.Context(), p, body)
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusCreated, res)
			})
		}

		if apprSvc != nil {
			r.Get("/approvals", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				list, err := apprSvc.List(req.Context(), p)
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusOK, map[string]any{"approvals": list})
			})
			r.Get("/approvals/{id}", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				res, err := apprSvc.Get(req.Context(), p, chi.URLParam(req, "id"))
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusOK, res)
			})
			r.Post("/approvals/{id}/decide", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				var body struct {
					Status            ports.ApprovalStatus `json:"status"`
					Reason            string               `json:"reason"`
					AllowSelfApproval bool                 `json:"allowSelfApproval"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
					return
				}
				// Production profile never permits self-approval
				allowSelf := body.AllowSelfApproval && app.Config.Profile != "server"
				res, err := apprSvc.Decide(req.Context(), p, chi.URLParam(req, "id"), body.Status, body.Reason, allowSelf)
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusOK, res)
			})
			r.Post("/integrations/{provider}/events", func(w http.ResponseWriter, req *http.Request) {
				prov := chi.URLParam(req, "provider")
				var raw json.RawMessage
				if err := json.NewDecoder(req.Body).Decode(&raw); err != nil {
					httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
					return
				}
				hdrs := map[string]string{}
				for k, vs := range req.Header {
					if len(vs) > 0 {
						hdrs[k] = vs[0]
					}
				}
				appr, dup, err := apprSvc.HandleExternalCallback(req.Context(), prov, req.URL.Query().Get("org"), hdrs, raw)
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusOK, map[string]any{"approval": appr, "duplicate": dup})
			})
		}

		if relSvc != nil {
			r.Post("/release-plans", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				var body releases.PlanRequest
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
					return
				}
				plan, err := relSvc.CreatePlan(req.Context(), p, body)
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusCreated, plan)
			})
			r.Get("/release-plans/{id}", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				plan, err := app.Store.GetReleasePlan(req.Context(), p.WorkspaceID, chi.URLParam(req, "id"))
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusOK, plan)
			})
			r.Get("/releases", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				list, err := relSvc.List(req.Context(), p)
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusOK, map[string]any{"releases": list})
			})
			r.Post("/releases", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				app.HTTP.WithIdempotency(w, req, p, "release.submit", func(raw []byte) (int, any, error) {
					var body releases.SubmitInput
					if err := json.Unmarshal(raw, &body); err != nil {
						return 0, nil, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON")
					}
					rel, err := relSvc.Submit(req.Context(), p, body)
					if err != nil {
						return 0, nil, err
					}
					return http.StatusCreated, rel, nil
				})
			})
			r.Get("/releases/{id}", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				rel, err := relSvc.Get(req.Context(), p, chi.URLParam(req, "id"))
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusOK, rel)
			})
			r.Post("/releases/{id}/actions", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				var body releases.ActionInput
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
					return
				}
				rel, err := relSvc.Action(req.Context(), p, chi.URLParam(req, "id"), body)
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusOK, rel)
			})
			// SSE + JSON cursor polling for cross-replica event resume (ARC-11)
			r.Get("/releases/{id}/events", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				relID := chi.URLParam(req, "id")
				if _, err := relSvc.Get(req.Context(), p, relID); err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				afterSeq := int64(0)
				if lei := req.Header.Get("Last-Event-ID"); lei != "" {
					afterSeq, _ = strconv.ParseInt(lei, 10, 64)
				} else if q := req.URL.Query().Get("afterSeq"); q != "" {
					afterSeq, _ = strconv.ParseInt(q, 10, 64)
				}
				if req.Header.Get("Accept") == "text/event-stream" || req.URL.Query().Get("stream") == "1" {
					w.Header().Set("Content-Type", "text/event-stream")
					w.Header().Set("Cache-Control", "no-cache")
					w.Header().Set("Connection", "keep-alive")
					flusher, ok := w.(http.Flusher)
					if !ok {
						httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeInternal, "streaming unsupported"))
						return
					}
					// Expired cursor detection: if client supplies a negative/stale cursor predating retained events, signal reload (ARC-11).
					evs, _ := app.Store.ListReleaseEvents(req.Context(), relID, afterSeq, 500)
					if req.URL.Query().Get("simulateExpiredCursor") == "1" || (afterSeq > 0 && len(evs) > 0 && evs[0].Seq > afterSeq+1) {
						fmt.Fprintf(w, "event: reload_required\ndata: {\"reason\":\"cursor expired; reload snapshot\"}\n\n")
						flusher.Flush()
						return
					}
					for _, ev := range evs {
						fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.Seq, ev.EventType, ev.Payload)
						afterSeq = ev.Seq
					}
					flusher.Flush()
					// Poll for live events while checking permission/revocation every tick
					tick := time.NewTicker(250 * time.Millisecond)
					defer tick.Stop()
					maxWait := time.NewTimer(15 * time.Second)
					defer maxWait.Stop()
					for {
						select {
						case <-req.Context().Done():
							return
						case <-maxWait.C:
							return
						case <-tick.C:
							// Live permission check so revoked access stops the stream immediately (ARC-11)
							tok := ""
							if auth := req.Header.Get("Authorization"); len(auth) > 7 {
								tok = auth[7:]
							} else if c, err := req.Cookie("opsdock_session"); err == nil {
								tok = c.Value
							} else {
								tok = req.URL.Query().Get("access_token")
							}
							if tok != "" {
								if _, err := app.Identity.Authenticate(req.Context(), tok); err != nil {
									fmt.Fprintf(w, "event: auth_revoked\ndata: {\"reason\":\"session revoked\"}\n\n")
									flusher.Flush()
									return
								}
							}
							newEvs, _ := app.Store.ListReleaseEvents(req.Context(), relID, afterSeq, 100)
							for _, ev := range newEvs {
								fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.Seq, ev.EventType, ev.Payload)
								afterSeq = ev.Seq
							}
							if len(newEvs) > 0 {
								flusher.Flush()
							}
						}
					}
				}
				evs, err := app.Store.ListReleaseEvents(req.Context(), relID, afterSeq, 500)
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusOK, map[string]any{"events": evs, "cursor": afterSeq})
			})
			// Schedule endpoint (ARC-09)
			r.Post("/schedules", func(w http.ResponseWriter, req *http.Request) {
				p, _ := kernel.PrincipalFromContext(req.Context())
				var sc ports.ScheduleRecord
				if err := json.NewDecoder(req.Body).Decode(&sc); err != nil {
					httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
					return
				}
				sc.WorkspaceID = p.WorkspaceID
				if sc.Timezone == "" {
					sc.Timezone = "UTC"
				}
				if sc.ScheduledAt.IsZero() {
					sc.ScheduledAt = time.Now().UTC()
				}
				inserted, err := app.Store.CreateSchedule(req.Context(), sc)
				if err != nil {
					httpapi.WriteError(w, req, err)
					return
				}
				httpapi.WriteJSON(w, http.StatusCreated, map[string]any{"schedule": sc, "created": inserted})
			})
		}
	})

	if relSvc != nil && app.Config.HasRole("scheduler") {
		app.BackgroundLoops = append(app.BackgroundLoops, func(ctx context.Context) {
			t := time.NewTicker(200 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					_, _ = relSvc.RunSchedulerOnce(ctx)
				}
			}
		})
	}
	if relSvc != nil && app.Config.HasRole("worker") {
		conc := app.Config.Jobs.Concurrency
		if conc <= 0 {
			conc = 1
		}
		for i := 0; i < conc; i++ {
			app.BackgroundLoops = append(app.BackgroundLoops, func(ctx context.Context) {
				t := time.NewTicker(100 * time.Millisecond)
				defer t.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-t.C:
						for {
							worked, _ := relSvc.RunWorkerOnce(ctx)
							if !worked || ctx.Err() != nil {
								break
							}
						}
					}
				}
			})
		}
	}
	return nil
}
