//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/cloudops"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/plugins/cloud/s3_store"
)

func init() {
	ExtraFactoryProviders = append(ExtraFactoryProviders, func() []kernel.PluginFactory {
		return []kernel.PluginFactory{
			&cloudopsModuleFactory{},
			s3_store.NewFactory(),
		}
	})
	ExtraAppHooks = append(ExtraAppHooks, wireCloudOpsApp)
}

type cloudopsModuleFactory struct{}

func (f *cloudopsModuleFactory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           "cloudops",
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindModule,
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"cloud.finops", "cloud.s3", "tpl.feature_flags", "gw.api_consumers", "plt.runbooks", "iam.policy_sim"},
		Permissions:  []string{"cloud.read", "cloud.write"},
		UI: kernel.UIConfig{Contributions: []kernel.UIContribution{
			{Slot: "nav.primary", Component: "cloudops-nav", Requires: "cloud.finops"},
		}},
	}
}
func (f *cloudopsModuleFactory) ValidateConfig(map[string]any) error       { return nil }
func (f *cloudopsModuleFactory) New(map[string]any) (kernel.Plugin, error) { return &cloudopsPlugin{}, nil }

type cloudopsPlugin struct{}

func (p *cloudopsPlugin) Register(_ context.Context, host kernel.PluginHost) error {
	stRaw, _ := host.LookupService("store")
	p2Store, ok := stRaw.(ports.P2Store)
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "store does not implement P2Store")
	}
	secRaw, _ := host.LookupService("secrets")
	authzRaw, _ := host.LookupService("authz")
	auditRaw, _ := host.LookupService("audit")
	svc := cloudops.NewService(p2Store, secRaw.(ports.SecretStore), authzRaw.(kernel.Authorizer), auditRaw.(ports.AuditWriter))
	return host.RegisterService("cloudops.service", svc)
}
func (p *cloudopsPlugin) Start(context.Context) error  { return nil }
func (p *cloudopsPlugin) Health(context.Context) error { return nil }
func (p *cloudopsPlugin) Drain(context.Context) error  { return nil }
func (p *cloudopsPlugin) Stop(context.Context) error   { return nil }

func wireCloudOpsApp(_ context.Context, app *App) error {
	getSvc := func() (*cloudops.Service, bool) {
		if !app.Plugins.IsEnabled("cloudops") {
			return nil, false
		}
		raw, ok := app.Ports.Lookup("cloudops.service")
		if !ok {
			return nil, false
		}
		return raw.(*cloudops.Service), true
	}

	app.HTTP.AddRoutes(func(r chi.Router) {
		// CLD-01: Cloud Accounts
		r.Get("/cloud/accounts", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListCloudAccounts(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/cloud/accounts", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				ports.CloudAccount
				AllowWrite bool `json:"allowWrite"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			created, err := svc.CreateCloudAccount(req.Context(), p, body.CloudAccount, body.AllowWrite)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, created)
		})

		// CLD-02..07: Cloud Assets & Cost Allocation Report
		r.Get("/cloud/assets", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListCloudAssets(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/cloud/assets", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var asset ports.CloudAsset
			if err := json.NewDecoder(req.Body).Decode(&asset); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertCloudAsset(req.Context(), p, asset)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})
		r.Get("/cloud/cost-report", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			rep, err := svc.BuildCostAllocationReport(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, rep)
		})

		// CLD-06: S3 / MinIO Object Storage Governance
		r.Get("/cloud/s3/buckets", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			accountID := req.URL.Query().Get("accountId")
			buckets, err := svc.S3ListBuckets(req.Context(), p, accountID)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"buckets": buckets})
		})
		r.Post("/cloud/s3/buckets", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				AccountID string `json:"accountId"`
				Bucket    string `json:"bucket"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			if err := svc.S3CreateBucket(req.Context(), p, body.AccountID, body.Bucket); err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, map[string]any{"bucket": body.Bucket, "status": "created"})
		})
		r.Post("/cloud/s3/objects", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var body struct {
				AccountID string `json:"accountId"`
				Bucket    string `json:"bucket"`
				Key       string `json:"key"`
				Content   string `json:"content"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			if err := svc.S3PutObject(req.Context(), p, body.AccountID, body.Bucket, body.Key, []byte(body.Content)); err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, map[string]any{"bucket": body.Bucket, "key": body.Key, "bytes": len(body.Content)})
		})
		r.Get("/cloud/s3/objects", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			accountID := req.URL.Query().Get("accountId")
			bucket := req.URL.Query().Get("bucket")
			key := req.URL.Query().Get("key")
			data, err := svc.S3GetObject(req.Context(), p, accountID, bucket, key)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"bucket": bucket, "key": key, "content": string(data)})
		})

		// TPL-09: Feature Flags
		r.Get("/feature-flags", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListFeatureFlags(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/feature-flags", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var flag ports.FeatureFlag
			if err := json.NewDecoder(req.Body).Decode(&flag); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertFeatureFlag(req.Context(), p, flag)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})

		// GW-07: API Consumers & Revocation
		r.Get("/api-consumers", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListAPIConsumers(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/api-consumers", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var c ports.APIConsumer
			if err := json.NewDecoder(req.Body).Decode(&c); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.CreateAPIConsumer(req.Context(), p, c)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, res)
		})
		r.Post("/api-consumers/{id}/revoke", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			if err := svc.RevokeAPIConsumer(req.Context(), p, chi.URLParam(req, "id")); err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"status": "revoked"})
		})

		// PLT-09: Runbooks
		r.Get("/runbooks", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			items, err := svc.ListRunbooks(req.Context(), p)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		r.Post("/runbooks", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var rb ports.Runbook
			if err := json.NewDecoder(req.Body).Decode(&rb); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			saved, err := svc.UpsertRunbook(req.Context(), p, rb)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusCreated, saved)
		})

		// IAM-13: Policy Dry-Run Simulation
		r.Post("/policies/simulate", func(w http.ResponseWriter, req *http.Request) {
			svc, ok := getSvc()
			if !ok {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "cloudops plugin disabled"))
				return
			}
			p, _ := kernel.PrincipalFromContext(req.Context())
			var simReq ports.PolicySimulationRequest
			if err := json.NewDecoder(req.Body).Decode(&simReq); err != nil {
				httpapi.WriteError(w, req, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
				return
			}
			res, err := svc.SimulatePolicyChange(req.Context(), p, simReq)
			if err != nil {
				httpapi.WriteError(w, req, err)
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, res)
		})
	})
	return nil
}
