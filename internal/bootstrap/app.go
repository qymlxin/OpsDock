package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"example.com/opsdock/internal/adapters/httpapi"
	"example.com/opsdock/internal/adapters/storage/sqlite"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/catalog"
	"example.com/opsdock/internal/modules/materials"
	"example.com/opsdock/internal/platform/audit"
	"example.com/opsdock/internal/platform/authz"
	"example.com/opsdock/internal/platform/capabilities"
	"example.com/opsdock/internal/platform/identity"
	"example.com/opsdock/internal/platform/secrets"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/plugins/materials/configyaml"
	ocimaterial "example.com/opsdock/plugins/materials/oci"
)

// ExtraFactoryProvider allows optional plugin sets (M1/M6/M7/minimal build tags) to register without init() side effects.
var ExtraFactoryProviders []func() []kernel.PluginFactory

// StoreOpeners lets storage drivers (e.g., postgres) plug in cleanly via build tags or registration.
var StoreOpeners = map[string]func(ctx context.Context, cfg kernel.Config, sec ports.SecretStore) (ports.Store, error){}

// ExtraAppHooks lets M1/M2/M6 subsystems wire routes, scheduler loops, and worker loops onto App.
var ExtraAppHooks []func(ctx context.Context, app *App) error

// App is the unified assembled OpsDock runtime for local and server modes.
type App struct {
	Config   kernel.Config
	Logger   *slog.Logger
	Store    ports.Store
	Secrets  ports.SecretStore
	Audit    ports.AuditWriter
	Authz    *authz.Engine
	Identity *identity.Service
	Ports    *kernel.PortRegistry
	Plugins  *kernel.Manager
	Caps     *capabilities.Service
	Catalog  *catalog.Service
	Mats     *materials.Service
	HTTP     *httpapi.Server

	httpServer *http.Server
	listener   net.Listener
	mu         sync.Mutex
	bgCancel   context.CancelFunc
	bgWG       sync.WaitGroup
	// Exposed so worker/scheduler hooks can append background loops cleanly.
	BackgroundLoops []func(ctx context.Context)
	OnStop          []func(ctx context.Context) error
}

// AllFactories returns every explicitly registered plugin factory (zero init() side effects).
func AllFactories() []kernel.PluginFactory {
	list := []kernel.PluginFactory{
		NewCatalogPluginFactory(),
		NewMaterialsPluginFactory(),
		ocimaterial.NewFactory(),
		configyaml.NewFactory(),
	}
	for _, fn := range ExtraFactoryProviders {
		list = append(list, fn()...)
	}
	return list
}

// NewApp constructs and validates the runtime graph without starting HTTP or background loops.
func NewApp(ctx context.Context, cfg kernel.Config, logger *slog.Logger) (*App, error) {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}
	sec := secrets.NewStore()

	store, err := openStore(ctx, cfg, sec)
	if err != nil {
		return nil, err
	}
	// SQLite local mode auto-migrates on startup; Postgres checks schema compatibility unless migrate command ran.
	if cfg.Storage.Driver == "sqlite" {
		if err := store.Migrate(ctx); err != nil {
			_ = store.Close()
			return nil, fmt.Errorf("sqlite migrate: %w", err)
		}
	} else {
		if err := store.CheckSchemaCompatibility(ctx); err != nil {
			_ = store.Close()
			return nil, err
		}
	}

	aud := audit.NewService(store)
	az, err := authz.NewEngine(store)
	if err != nil {
		_ = store.Close()
		return nil, err
	}
	idSvc, err := identity.NewService(cfg, store)
	if err != nil {
		_ = store.Close()
		return nil, err
	}
	if cfg.Identity.Provider == "oidc" {
		_ = idSvc.ConfigureOIDC(ctx, sec)
	}

	portReg := kernel.NewPortRegistry()
	_ = portReg.Register("store", store)
	_ = portReg.Register("secrets", sec)
	_ = portReg.Register("audit", aud)
	_ = portReg.Register("authz", az)
	_ = portReg.Register("identity", idSvc)

	mgr := kernel.NewManager(cfg, portReg)
	_ = portReg.Register("plugin.manager", mgr)
	for _, f := range AllFactories() {
		if err := mgr.RegisterFactory(f); err != nil {
			_ = store.Close()
			return nil, err
		}
	}

	app := &App{
		Config:   cfg,
		Logger:   logger,
		Store:    store,
		Secrets:  sec,
		Audit:    aud,
		Authz:    az,
		Identity: idSvc,
		Ports:    portReg,
		Plugins:  mgr,
	}

	if err := mgr.Start(ctx); err != nil {
		_ = store.Close()
		return nil, err
	}

	if v, ok := portReg.Lookup("catalog.service"); ok {
		app.Catalog = v.(*catalog.Service)
	}
	if v, ok := portReg.Lookup("materials.service"); ok {
		app.Mats = v.(*materials.Service)
	}
	app.Caps = capabilities.NewService(cfg, mgr, az, store)

	app.HTTP = httpapi.NewServer(httpapi.Deps{
		Config:    cfg,
		Store:     store,
		Plugins:   mgr,
		Authz:     az,
		Audit:     aud,
		Identity:  idSvc,
		Caps:      app.Caps,
		Catalog:   app.Catalog,
		Materials: app.Mats,
	})

	for _, hook := range ExtraAppHooks {
		if err := hook(ctx, app); err != nil {
			_ = mgr.Stop(ctx)
			_ = store.Close()
			return nil, err
		}
	}

	return app, nil
}

func openStore(ctx context.Context, cfg kernel.Config, sec ports.SecretStore) (ports.Store, error) {
	if cfg.Storage.Driver == "sqlite" {
		return sqlite.Open(cfg.Storage.DataDir)
	}
	if opener, ok := StoreOpeners[cfg.Storage.Driver]; ok {
		return opener(ctx, cfg, sec)
	}
	return nil, kernel.NewError(kernel.ErrCodeUnavailable, fmt.Sprintf("storage driver %q is not compiled or registered", cfg.Storage.Driver))
}

// Start begins HTTP listening (if role=api) and background loops (scheduler/worker).
func (a *App) Start(ctx context.Context) error {
	bgCtx, cancel := context.WithCancel(ctx)
	a.mu.Lock()
	a.bgCancel = cancel
	a.mu.Unlock()

	if a.Config.HasRole("api") {
		addr := a.Config.HTTP.Listen
		if addr == "" {
			addr = "127.0.0.1:0"
		}
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			cancel()
			return fmt.Errorf("listen %s: %w", addr, err)
		}
		a.mu.Lock()
		a.listener = ln
		a.httpServer = &http.Server{
			Handler:           a.HTTP.Handler(),
			ReadHeaderTimeout: 10 * time.Second,
		}
		a.mu.Unlock()
		a.bgWG.Add(1)
		go func() {
			defer a.bgWG.Done()
			if err := a.httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
				a.Logger.Error("http server error", "err", err)
			}
		}()
	}

	// Register node capability heartbeat
	a.registerHeartbeat(bgCtx)
	a.bgWG.Add(1)
	go func() {
		defer a.bgWG.Done()
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-bgCtx.Done():
				return
			case <-t.C:
				a.registerHeartbeat(bgCtx)
			}
		}
	}()

	for _, loop := range a.BackgroundLoops {
		fn := loop
		a.bgWG.Add(1)
		go func() {
			defer a.bgWG.Done()
			fn(bgCtx)
		}()
	}

	return nil
}

func (a *App) registerHeartbeat(ctx context.Context) {
	statuses := a.Plugins.Statuses(ctx)
	var enabled []string
	versions := make(map[string]string, len(statuses))
	for _, st := range statuses {
		if st.Enabled && st.State == kernel.StateStarted {
			enabled = append(enabled, st.ID)
			versions[st.ID] = st.Version
		}
	}
	epoch := a.Config.Cluster.ConfigEpoch
	if epoch <= 0 {
		epoch = 1
	}
	_ = a.Store.UpsertNodeCapability(ctx, ports.NodeCapability{
		NodeID:      a.Config.Cluster.NodeID,
		Roles:       a.Config.Roles,
		NetworkZone: a.Config.Cluster.NetworkZone,
		ConfigEpoch: epoch,
		Plugins:     enabled,
		Versions:    versions,
		Healthy:     true,
		HeartbeatAt: time.Now().UTC(),
	})
}

// BaseURL returns the listening http:// URL when role=api is started.
func (a *App) BaseURL() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.listener == nil {
		return ""
	}
	return "http://" + a.listener.Addr().String()
}

// Stop gracefully shuts down HTTP, background loops, plugins, and storage.
func (a *App) Stop(ctx context.Context) error {
	a.mu.Lock()
	cancel := a.bgCancel
	srv := a.httpServer
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if srv != nil {
		_ = srv.Shutdown(ctx)
	}
	a.bgWG.Wait()
	for i := len(a.OnStop) - 1; i >= 0; i-- {
		_ = a.OnStop[i](ctx)
	}
	_ = a.Plugins.Stop(ctx)
	return a.Store.Close()
}
