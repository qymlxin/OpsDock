//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/materials"
	"example.com/opsdock/internal/modules/releases"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/plugins/approval/dingtalk"
	"example.com/opsdock/plugins/ci/jenkins"
	deployk8s "example.com/opsdock/plugins/deploy/kubernetes"
	"example.com/opsdock/plugins/observe/links"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{
			jenkins.NewFactory(),
			dingtalk.NewFactory(),
			deployk8s.NewFactory(),
			links.NewFactory(),
		}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireM6App)
}

func wireM6App(_ context.Context, app *App) error {
	app.HTTP.AddRoutes(func(r chi.Router) {
		// CI connector endpoints (CI-01, CI-02)
		r.Post("/ci/{provider}/trigger", func(w http.ResponseWriter, req *http.Request) {
			p, _ := kernel.PrincipalFromContext(req.Context())
			provID := chi.URLParam(req, "provider")
			if !app.Plugins.IsEnabled(provID) {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "CI provider "+provID+" disabled"))
				return
			}
			raw, ok := app.Ports.Lookup("ci.provider." + provID)
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeUnavailable, "CI provider "+provID+" not configured"))
				return
			}
			var body struct {
				JobName string            `json:"jobName"`
				Params  map[string]string `json:"params"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			if err := kernel.EnforceAuthz(req.Context(), app.Authz, kernel.AuthzRequest{
				Principal: p, WorkspaceID: p.WorkspaceID, Action: "material.version.create", Resource: "ci", ResourceID: body.JobName,
			}); err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			runID, err := raw.(ports.CIProvider).Trigger(req.Context(), body.JobName, body.Params)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, map[string]any{"provider": provID, "jobName": body.JobName, "runId": runID})
		})

		r.Get("/ci/{provider}/runs/{job}/{runId}", func(w http.ResponseWriter, req *http.Request) {
			provID := chi.URLParam(req, "provider")
			raw, ok := app.Ports.Lookup("ci.provider." + provID)
			if !ok || !app.Plugins.IsEnabled(provID) {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "CI provider unavailable"))
				return
			}
			res, err := raw.(ports.CIProvider).GetRun(req.Context(), chi.URLParam(req, "job"), chi.URLParam(req, "runId"))
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})

		// CI webhook ingestion with HMAC verification, dedup & automatic immutable artifact.oci registration (CI-01)
		r.Post("/ci/{provider}/webhook", func(w http.ResponseWriter, req *http.Request) {
			p, _ := kernel.PrincipalFromContext(req.Context())
			provID := chi.URLParam(req, "provider")
			rawProv, ok := app.Ports.Lookup("ci.provider." + provID)
			if !ok || !app.Plugins.IsEnabled(provID) {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "CI provider unavailable"))
				return
			}
			bodyBytes, _ := io.ReadAll(req.Body)
			hdrs := map[string]string{}
			for k, vs := range req.Header {
				if len(vs) > 0 {
					hdrs[k] = vs[0]
				}
			}
			evID, res, err := rawProv.(ports.CIProvider).VerifyWebhook(req.Context(), hdrs, bodyBytes)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			inserted, err := app.Store.RecordExternalEvent(req.Context(), ports.ExternalEventRecord{
				Provider: provID, Org: p.WorkspaceID, EventID: evID, PayloadHash: materials.SHA256Hex(bodyBytes), ProcessedAt: time.Now().UTC(),
			})
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			if !inserted {
				httpapi.WriteJSON(w, http.StatusOK, map[string]any{"duplicate": true, "eventId": evID, "run": res})
				return
			}
			matID := req.URL.Query().Get("materialId")
			var registered *ports.MaterialVersion
			if matID != "" && res.Status == "succeeded" && res.TestPassed && strings.HasPrefix(res.Digest, "sha256:") && app.Mats != nil {
				repo := strings.Split(res.ImageRef, ":")[0]
				if repo == "" {
					repo = matID
				}
				mv, merr := app.Mats.RegisterVersion(req.Context(), p, materials.RegisterVersionInput{
					MaterialID: matID,
					VersionID:  fmt.Sprintf("%s-%s", provID, res.RunID),
					Source:     provID,
					ContentRef: res.ImageRef,
					Digest:     res.Digest,
					Metadata:   map[string]any{"repository": repo, "commitSha": res.CommitSHA, "buildRunId": res.RunID},
				})
				if merr == nil {
					registered = &mv
				}
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"duplicate": false, "eventId": evID, "run": res, "materialVersion": registered})
		})

		// Observability scoped links & Prometheus health evaluation (OBS-01, OBS-02, ARC-18)
		r.Get("/observe/links", func(w http.ResponseWriter, req *http.Request) {
			p, _ := kernel.PrincipalFromContext(req.Context())
			if !app.Plugins.IsEnabled(links.PluginID) {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "observe.links disabled"))
				return
			}
			targetID := req.URL.Query().Get("targetId")
			serviceID := req.URL.Query().Get("serviceId")
			tgt, err := app.Catalog.GetTarget(req.Context(), p, p.WorkspaceID, targetID)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			raw, ok := app.Ports.Lookup("observe.provider." + links.PluginID)
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeUnavailable, "observability provider not configured"))
				return
			}
			obs := raw.(ports.ObservabilityProvider)
			to := time.Now().UTC()
			from := to.Add(-1 * time.Hour)
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{
				"targetId":     tgt.ID,
				"serviceId":    serviceID,
				"dashboardUrl": obs.BuildDashboardLink(serviceID, tgt.ID, from, to),
				"logsUrl":      obs.BuildLogsLink(serviceID, tgt.ID, from, to),
			})
		})

		r.Get("/observe/health", func(w http.ResponseWriter, req *http.Request) {
			p, _ := kernel.PrincipalFromContext(req.Context())
			if !app.Plugins.IsEnabled(links.PluginID) {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "observe.links disabled"))
				return
			}
			targetID := req.URL.Query().Get("targetId")
			tgt, err := app.Catalog.GetTarget(req.Context(), p, p.WorkspaceID, targetID)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			raw, ok := app.Ports.Lookup("observe.provider." + links.PluginID)
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeUnavailable, "observability provider not configured"))
				return
			}
			eval, err := raw.(ports.ObservabilityProvider).QueryHealth(req.Context(), tgt, 5*time.Minute)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, eval)
		})

		// Kubernetes workload view (RUN-02, namespace & target authz enforced)
		r.Get("/workloads/{targetId}", func(w http.ResponseWriter, req *http.Request) {
			p, _ := kernel.PrincipalFromContext(req.Context())
			targetID := chi.URLParam(req, "targetId")
			tgt, err := app.Catalog.GetTarget(req.Context(), p, p.WorkspaceID, targetID)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			relRaw, ok := app.Ports.Lookup("releases.service")
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "releases service disabled"))
				return
			}
			dep, ok := relRaw.(*releases.Service).Deployer(tgt.Deployer)
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "deployer "+tgt.Deployer+" disabled"))
				return
			}
			obs, err := dep.Observe(req.Context(), tgt, "observe-"+targetID)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{
				"targetId":     tgt.ID,
				"namespace":    tgt.Namespace,
				"deployer":     tgt.Deployer,
				"healthStatus": obs.HealthStatus,
				"evidence":     obs.Evidence,
			})
		})
	})
	return nil
}
