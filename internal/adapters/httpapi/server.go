package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/catalog"
	"example.com/opsdock/internal/modules/materials"
	"example.com/opsdock/internal/platform/capabilities"
	"example.com/opsdock/internal/platform/identity"
	"example.com/opsdock/internal/platform/secrets"
	"example.com/opsdock/internal/ports"
)

// Server exposes the versioned HTTP API using Chi v5.
type Server struct {
	cfg      kernel.Config
	store    ports.Store
	plugins  *kernel.Manager
	authz    kernel.Authorizer
	audit    ports.AuditWriter
	identity *identity.Service
	caps     *capabilities.Service
	catalog  *catalog.Service
	mats     *materials.Service
	router        *chi.Mux
	limiter       *rateLimiter
	featureFilter FeatureFilter
	// Optional extension handlers wired by M1/M6 modules
	extraRoutes []func(r chi.Router)
}

type Deps struct {
	Config    kernel.Config
	Store     ports.Store
	Plugins   *kernel.Manager
	Authz     kernel.Authorizer
	Audit     ports.AuditWriter
	Identity  *identity.Service
	Caps      *capabilities.Service
	Catalog   *catalog.Service
	Materials *materials.Service
}

func NewServer(d Deps) *Server {
	s := &Server{
		cfg:      d.Config,
		store:    d.Store,
		plugins:  d.Plugins,
		authz:    d.Authz,
		audit:    d.Audit,
		identity: d.Identity,
		caps:     d.Caps,
		catalog:  d.Catalog,
		mats:     d.Materials,
		limiter:  newRateLimiter(d.Config.HTTP.RateLimitPerMin),
	}
	s.buildRouter()
	return s
}

func (s *Server) SetFeatureFilter(f FeatureFilter) {
	s.featureFilter = f
}

func (s *Server) AddRoutes(fn func(r chi.Router)) {
	s.extraRoutes = append(s.extraRoutes, fn)
	s.buildRouter()
}

func (s *Server) Handler() http.Handler {
	return s.router
}

func (s *Server) buildRouter() {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(s.requestIDMiddleware)
	r.Use(s.securityHeadersMiddleware)
	r.Use(s.corsMiddleware)
	r.Use(s.rateLimitMiddleware)

	// Public health probes (no sensitive info leaked)
	r.Get("/health/live", func(w http.ResponseWriter, req *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":     "ok",
			"instanceId": s.cfg.InstanceID,
			"version":    kernel.Version,
		})
	})
	r.Get("/health/ready", func(w http.ResponseWriter, req *http.Request) {
		if err := s.store.Ping(req.Context()); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready", "reason": "storage_unavailable"})
			return
		}
		rec, _ := s.store.IsRecoveryMode(req.Context())
		writeJSON(w, http.StatusOK, map[string]any{
			"status":       "ready",
			"instanceId":   s.cfg.InstanceID,
			"roles":        s.cfg.Roles,
			"recoveryMode": rec,
		})
	})

	// Public pairing & OIDC token exchange
	r.Post("/api/v1/pairing/exchange", s.handlePairingExchange)
	r.Post("/api/v1/auth/oidc/exchange", s.handleOIDCExchange)

	// Authenticated API v1
	r.Route("/api/v1", func(ar chi.Router) {
		ar.Use(s.authMiddleware)
		ar.Use(s.editionGateMiddleware)

		ar.Get("/session", s.handleGetSession)
		ar.Post("/session/logout", s.handleLogout)
		ar.Get("/capabilities", s.handleCapabilities)
		ar.Get("/admin/plugins", s.handleAdminPlugins)
		ar.Post("/admin/plugins/{id}/drain", s.handleAdminDrainPlugin)
		ar.Get("/admin/nodes", s.handleAdminNodes)
		ar.Get("/audit-events", s.handleListAudit)

		// Catalog
		ar.Group(func(cr chi.Router) {
			cr.Use(s.requirePlugin("catalog"))
			cr.Get("/projects", s.handleListProjects)
			cr.Post("/projects", s.handleCreateProject)
			cr.Get("/services", s.handleListServices)
			cr.Post("/services", s.handleCreateService)
			cr.Get("/services/{id}", s.handleGetService)
			cr.Post("/services/{id}/units", s.handleCreateUnit)
			cr.Get("/services/{id}/units", s.handleListUnits)
			cr.Get("/targets", s.handleListTargets)
			cr.Post("/targets", s.handleCreateTarget)
			cr.Get("/targets/{id}", s.handleGetTarget)
			cr.Put("/targets/{id}", s.handleUpdateTarget)
		})

		// Materials & Bundles
		ar.Group(func(mr chi.Router) {
			mr.Use(s.requirePlugin("materials"))
			mr.Get("/material-types", s.handleListMaterialTypes)
			mr.Get("/material-types/{id}/schemas/{version}", s.handleGetMaterialSchema)
			mr.Get("/materials", s.handleListMaterials)
			mr.Post("/materials", s.handleCreateMaterial)
			mr.Get("/materials/{id}", s.handleGetMaterial)
			mr.Get("/materials/{id}/versions", s.handleListVersions)
			mr.Post("/materials/{id}/versions", s.handleCreateVersion)
			mr.Delete("/materials/{id}/versions/{versionId}", s.handleDeleteVersion)
			mr.Patch("/materials/{id}/versions/{versionId}/status", s.handleUpdateVersionStatus)
			mr.Get("/bundles", s.handleListBundles)
			mr.Post("/bundles", s.handleCreateBundle)
			mr.Get("/bundles/{id}", s.handleGetBundle)
		})

		// Extra routes from M1/M6 modules
		for _, fn := range s.extraRoutes {
			fn(ar)
		}
	})

	// Optional same-origin static assets for Web workbench
	if s.cfg.HTTP.StaticDir != "" {
		dir := s.cfg.HTTP.StaticDir
		r.NotFound(func(w http.ResponseWriter, req *http.Request) {
			if strings.HasPrefix(req.URL.Path, "/api/") {
				writeError(w, req, kernel.NewError(kernel.ErrCodeNotFound, "endpoint not found"))
				return
			}
			clean := filepath.Clean(strings.TrimPrefix(req.URL.Path, "/"))
			target := filepath.Join(dir, clean)
			if info, err := os.Stat(target); err == nil && !info.IsDir() {
				http.ServeFile(w, req, target)
				return
			}
			indexPath := filepath.Join(dir, "index.html")
			if _, err := os.Stat(indexPath); err == nil {
				http.ServeFile(w, req, indexPath)
				return
			}
			http.NotFound(w, req)
		})
	}

	s.router = r
}

func (s *Server) requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := r.Header.Get("X-Request-Id")
		if reqID == "" {
			reqID = kernel.NewRequestID()
		}
		w.Header().Set("X-Request-Id", reqID)
		ctx := kernel.WithRequestID(r.Context(), reqID)
		ctx = kernel.WithInstanceID(ctx, s.cfg.InstanceID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			allowed := false
			if len(s.cfg.HTTP.AllowedOrigins) > 0 {
				for _, ao := range s.cfg.HTTP.AllowedOrigins {
					if ao == "*" || ao == origin {
						allowed = true
						break
					}
				}
			} else if isLoopbackOrigin(origin) {
				allowed = true
			}
			if allowed {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Idempotency-Key, If-Match, X-Request-Id, Last-Event-ID")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Expose-Headers", "X-Request-Id, ETag")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLoopbackOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	h := u.Hostname()
	return h == "127.0.0.1" || h == "localhost" || h == "::1" || u.Scheme == "tauri" || u.Scheme == "http" && strings.HasSuffix(h, ".localhost")
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := extractToken(r)
		p, err := s.identity.Authenticate(r.Context(), token)
		if err != nil {
			writeError(w, r, err)
			return
		}
		ctx := kernel.WithPrincipal(r.Context(), p)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func extractToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if c, err := r.Cookie("opsdock_session"); err == nil && c.Value != "" {
		return c.Value
	}
	// Support SSE query token ONLY on /events endpoints where EventSource cannot send headers.
	if strings.HasSuffix(r.URL.Path, "/events") {
		if q := r.URL.Query().Get("access_token"); q != "" {
			return q
		}
	}
	return ""
}

func (s *Server) requirePlugin(pluginID string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if s.plugins != nil && !s.plugins.IsEnabled(pluginID) {
				writeError(w, r, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "plugin "+pluginID+" is disabled"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) handlePairingExchange(w http.ResponseWriter, r *http.Request) {
	// CSRF & Origin guard for loopback local pairing
	if origin := r.Header.Get("Origin"); origin != "" && !isLoopbackOrigin(origin) {
		writeError(w, r, kernel.NewError(kernel.ErrCodeForbidden, "cross-origin pairing forbidden"))
		return
	}
	var body struct {
		PairingCode string `json:"pairingCode"`
		WorkspaceID string `json:"workspaceId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, r, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON payload"))
		return
	}
	token, p, exp, err := s.identity.ExchangePairingCode(r.Context(), body.PairingCode, body.WorkspaceID)
	if err != nil {
		_ = s.audit.Record(r.Context(), ports.AuditEvent{
			WorkspaceID: "personal", ActorID: "anonymous", Action: "auth.pairing", Resource: "session",
			Outcome: "deny", Reason: "pairing exchange failed",
		})
		writeError(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "opsdock_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  exp,
	})
	_ = s.audit.Record(r.Context(), ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, ActorName: p.Name,
		Action: "auth.pairing", Resource: "session", Outcome: "ok",
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      token,
		"expiresAt":  exp.UTC().Format(time.RFC3339),
		"principal":  p,
		"instanceId": s.cfg.InstanceID,
	})
}

func (s *Server) handleOIDCExchange(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDToken string `json:"idToken"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, r, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON payload"))
		return
	}
	token, p, exp, err := s.identity.ExchangeOIDCToken(r.Context(), body.IDToken)
	if err != nil {
		_ = s.audit.Record(r.Context(), ports.AuditEvent{
			WorkspaceID: "team", ActorID: "anonymous", Action: "auth.oidc", Resource: "session",
			Outcome: "deny", Reason: err.Error(),
		})
		writeError(w, r, err)
		return
	}
	_ = s.audit.Record(r.Context(), ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, ActorName: p.Name,
		Action: "auth.oidc", Resource: "session", Outcome: "ok",
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      token,
		"expiresAt":  exp.UTC().Format(time.RFC3339),
		"principal":  p,
		"instanceId": s.cfg.InstanceID,
	})
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	locHeader := r.Header.Get("X-OpsDock-Locale")
	if locHeader == "" {
		locHeader = r.Header.Get("Accept-Language")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"instanceId":       s.cfg.InstanceID,
		"profile":          s.cfg.Profile,
		"roles":            s.cfg.Roles,
		"principal":        p,
		"locale":           kernel.ParseLocale(locHeader),
		"supportedLocales": kernel.SupportedLocales,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	tok := extractToken(r)
	if tok != "" {
		_ = s.identity.Revoke(r.Context(), tok)
	}
	http.SetCookie(w, &http.Cookie{
		Name: "opsdock_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "logged_out"})
}

func (s *Server) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	targetID := r.URL.Query().Get("targetId")
	writeJSON(w, http.StatusOK, s.caps.Resolve(r.Context(), p, targetID))
}

func (s *Server) handleAdminPlugins(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	if !p.IsAdmin {
		_ = s.audit.Record(r.Context(), ports.AuditEvent{
			WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "admin.plugins.read", Resource: "plugins",
			Outcome: "deny", Reason: "admin role required",
		})
		writeError(w, r, kernel.NewError(kernel.ErrCodeForbidden, "admin role required"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"instanceId": s.cfg.InstanceID,
		"plugins":    s.plugins.Statuses(r.Context()),
	})
}

func (s *Server) handleAdminDrainPlugin(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	if !p.IsAdmin {
		writeError(w, r, kernel.NewError(kernel.ErrCodeForbidden, "admin role required"))
		return
	}
	id := chi.URLParam(r, "id")
	dependents, err := s.plugins.DrainPlugin(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	// Update shared cluster config state so other nodes stop dispatching too.
	if st, err := s.store.GetClusterConfigState(r.Context()); err == nil {
		st.DesiredEpoch++
		st.EffectiveEpoch = st.DesiredEpoch
		found := false
		for _, dp := range st.DisabledPlugins {
			if dp == id {
				found = true
				break
			}
		}
		if !found {
			st.DisabledPlugins = append(st.DisabledPlugins, id)
		}
		_ = s.store.UpdateClusterConfigState(r.Context(), st)
	}
	_ = s.audit.Record(r.Context(), ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "admin.plugin.drain", Resource: "plugin", ResourceID: id, Outcome: "ok",
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"id":         id,
		"state":      "stopped",
		"dependents": dependents,
	})
}

func (s *Server) handleAdminNodes(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	if !p.IsAdmin {
		writeError(w, r, kernel.NewError(kernel.ErrCodeForbidden, "admin role required"))
		return
	}
	nodes, err := s.store.ListNodeCapabilities(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"nodes": nodes})
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	if err := kernel.EnforceAuthz(r.Context(), s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "audit.read", Resource: "audit",
	}); err != nil {
		writeError(w, r, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	events, err := s.audit.List(r.Context(), ports.AuditFilter{
		WorkspaceID: p.WorkspaceID,
		ProjectID:   r.URL.Query().Get("projectId"),
		TargetID:    r.URL.Query().Get("targetId"),
		ChangeID:    r.URL.Query().Get("changeId"),
		Limit:       limit,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

// --- Catalog handlers ---

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	list, err := s.catalog.ListProjects(r.Context(), p, r.URL.Query().Get("workspaceId"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": list})
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	var body ports.Project
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, r, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
		return
	}
	res, err := s.catalog.CreateProject(r.Context(), p, body)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleListServices(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	list, err := s.catalog.ListServices(r.Context(), p, r.URL.Query().Get("workspaceId"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"services": list})
}

func (s *Server) handleCreateService(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	s.withIdempotency(w, r, p, "service.create", func(raw []byte) (int, any, error) {
		var body ports.Service
		if err := json.Unmarshal(raw, &body); err != nil {
			return 0, nil, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON")
		}
		res, err := s.catalog.CreateService(r.Context(), p, body)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, res, nil
	})
}

func (s *Server) handleGetService(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	svc, err := s.catalog.GetService(r.Context(), p, r.URL.Query().Get("workspaceId"), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	units, _ := s.store.ListUnits(r.Context(), p.WorkspaceID, svc.ID)
	writeJSON(w, http.StatusOK, map[string]any{"service": svc, "units": units})
}

func (s *Server) handleCreateUnit(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	var body ports.DeploymentUnit
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, r, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
		return
	}
	body.ServiceID = chi.URLParam(r, "id")
	res, err := s.catalog.CreateUnit(r.Context(), p, body)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleListUnits(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	svcID := chi.URLParam(r, "id")
	if _, err := s.catalog.GetService(r.Context(), p, p.WorkspaceID, svcID); err != nil {
		writeError(w, r, err)
		return
	}
	units, err := s.store.ListUnits(r.Context(), p.WorkspaceID, svcID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"units": units})
}

func (s *Server) handleListTargets(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	list, err := s.catalog.ListTargets(r.Context(), p, r.URL.Query().Get("workspaceId"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"targets": list})
}

func (s *Server) handleCreateTarget(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	s.withIdempotency(w, r, p, "target.create", func(raw []byte) (int, any, error) {
		var body ports.Target
		if err := json.Unmarshal(raw, &body); err != nil {
			return 0, nil, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON")
		}
		res, err := s.catalog.CreateTarget(r.Context(), p, body)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, res, nil
	})
}

func (s *Server) handleGetTarget(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	tgt, err := s.catalog.GetTarget(r.Context(), p, r.URL.Query().Get("workspaceId"), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("ETag", `"`+strconv.Itoa(tgt.BindingRevision)+`"`)
	writeJSON(w, http.StatusOK, tgt)
}

func (s *Server) handleUpdateTarget(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	var body ports.Target
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, r, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
		return
	}
	body.ID = chi.URLParam(r, "id")
	expectedRev := body.BindingRevision
	if ifMatch := strings.Trim(r.Header.Get("If-Match"), `"`); ifMatch != "" {
		if n, err := strconv.Atoi(ifMatch); err == nil {
			expectedRev = n
		}
	}
	res, err := s.catalog.UpdateTarget(r.Context(), p, body, expectedRev)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// --- Materials handlers ---

func (s *Server) handleListMaterialTypes(w http.ResponseWriter, r *http.Request) {
	list, err := s.mats.ListMaterialTypes(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"materialTypes": list})
}

func (s *Server) handleGetMaterialSchema(w http.ResponseWriter, r *http.Request) {
	ver, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil {
		writeError(w, r, kernel.NewError(kernel.ErrCodeBadRequest, "invalid schema version"))
		return
	}
	ms, err := s.mats.GetMaterialSchema(r.Context(), chi.URLParam(r, "id"), ver)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, ms)
}

func (s *Server) handleListMaterials(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	list, err := s.mats.ListMaterials(r.Context(), p, r.URL.Query().Get("workspaceId"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"materials": list})
}

func (s *Server) handleCreateMaterial(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	s.withIdempotency(w, r, p, "material.create", func(raw []byte) (int, any, error) {
		var body ports.Material
		if err := json.Unmarshal(raw, &body); err != nil {
			return 0, nil, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON")
		}
		res, err := s.mats.CreateMaterial(r.Context(), p, body)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, res, nil
	})
}

func (s *Server) handleGetMaterial(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	m, err := s.mats.GetMaterial(r.Context(), p, r.URL.Query().Get("workspaceId"), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleListVersions(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	list, err := s.mats.ListVersions(r.Context(), p, r.URL.Query().Get("workspaceId"), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": list})
}

func (s *Server) handleCreateVersion(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	matID := chi.URLParam(r, "id")
	s.withIdempotency(w, r, p, "material.version.create:"+matID, func(raw []byte) (int, any, error) {
		var body materials.RegisterVersionInput
		if err := json.Unmarshal(raw, &body); err != nil {
			return 0, nil, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON")
		}
		body.MaterialID = matID
		res, err := s.mats.RegisterVersion(r.Context(), p, body)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, res, nil
	})
}

func (s *Server) handleDeleteVersion(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	if err := s.mats.DeleteVersion(r.Context(), p, r.URL.Query().Get("workspaceId"), chi.URLParam(r, "id"), chi.URLParam(r, "versionId")); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleUpdateVersionStatus(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, r, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON"))
		return
	}
	if err := s.mats.UpdateVersionStatus(r.Context(), p, p.WorkspaceID, chi.URLParam(r, "id"), chi.URLParam(r, "versionId"), body.Status); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": body.Status})
}

func (s *Server) handleListBundles(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	list, err := s.mats.ListBundles(r.Context(), p, r.URL.Query().Get("workspaceId"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"bundles": list})
}

func (s *Server) handleCreateBundle(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	s.withIdempotency(w, r, p, "bundle.create", func(raw []byte) (int, any, error) {
		var body struct {
			ID       string                  `json:"id"`
			Revision int                     `json:"revision"`
			Spec     ports.ReleaseBundleSpec `json:"spec"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			return 0, nil, kernel.NewError(kernel.ErrCodeBadRequest, "invalid JSON")
		}
		res, err := s.mats.CreateBundle(r.Context(), p, body.ID, body.Revision, body.Spec)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, res, nil
	})
}

func (s *Server) handleGetBundle(w http.ResponseWriter, r *http.Request) {
	p, _ := kernel.PrincipalFromContext(r.Context())
	rev, _ := strconv.Atoi(r.URL.Query().Get("revision"))
	b, err := s.mats.GetBundle(r.Context(), p, r.URL.Query().Get("workspaceId"), chi.URLParam(r, "id"), rev)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

// WithIdempotency executes a handler with Idempotency-Key deduplication and payload hash verification (A3/A4).
func (s *Server) WithIdempotency(w http.ResponseWriter, r *http.Request, p kernel.Principal, op string, fn func(raw []byte) (int, any, error)) {
	s.withIdempotency(w, r, p, op, fn)
}

func (s *Server) withIdempotency(w http.ResponseWriter, r *http.Request, p kernel.Principal, op string, fn func(raw []byte) (int, any, error)) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, r, kernel.NewError(kernel.ErrCodeBadRequest, "read body failed"))
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))

	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		status, payload, err := fn(raw)
		if err != nil {
			writeError(w, r, err)
			return
		}
		writeJSON(w, status, payload)
		return
	}
	sum := sha256.Sum256(bytes.TrimSpace(raw))
	reqHash := hex.EncodeToString(sum[:])

	// Serialize concurrent requests sharing the same (workspace, actor, op, Idempotency-Key) via a DB lock so exactly one executes (ARC-08).
	idemLockKey := "idem:" + p.WorkspaceID + ":" + p.ID + ":" + op + ":" + key
	acquired := false
	for i := 0; i < 40; i++ {
		if ok, lerr := s.store.AcquireResourceLock(r.Context(), idemLockKey, kernel.RequestIDFromContext(r.Context()), 15*time.Second); lerr == nil && ok {
			acquired = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if acquired {
		defer func() { _ = s.store.ReleaseResourceLock(r.Context(), idemLockKey, kernel.RequestIDFromContext(r.Context())) }()
	}

	if existing, found, err := s.store.GetIdempotency(r.Context(), p.WorkspaceID, p.ID, op, key); err == nil && found {
		if existing.RequestHash != reqHash {
			writeError(w, r, kernel.NewError(kernel.ErrCodeConflict, "Idempotency-Key reused with different request payload"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Idempotent-Replay", "true")
		w.WriteHeader(existing.StatusCode)
		_, _ = w.Write([]byte(existing.ResponseBody))
		return
	}

	status, payload, err := fn(raw)
	if err != nil {
		writeError(w, r, err)
		return
	}
	b, _ := json.Marshal(payload)
	_ = s.store.SaveIdempotency(r.Context(), ports.IdempotencyRecord{
		WorkspaceID:  p.WorkspaceID,
		ActorID:      p.ID,
		Operation:    op,
		Key:          key,
		RequestHash:  reqHash,
		StatusCode:   status,
		ResponseBody: string(b),
		CreatedAt:    time.Now().UTC(),
	})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func WriteJSON(w http.ResponseWriter, status int, v any) { writeJSON(w, status, v) }
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	writeError(w, r, err)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	reqID := kernel.RequestIDFromContext(r.Context())
	var ke *kernel.Error
	if errors.As(err, &ke) {
		resp := *ke
		resp.RequestID = reqID
		resp.Message = secrets.Scrub(resp.Message)
		writeJSON(w, ke.HTTPStatus(), resp)
		return
	}
	writeJSON(w, http.StatusInternalServerError, kernel.Error{
		Code:      kernel.ErrCodeInternal,
		Message:   secrets.Scrub(err.Error()),
		RequestID: reqID,
	})
}
