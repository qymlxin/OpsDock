package kernel

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// PluginKind describes the functional category of a plugin.
type PluginKind string

const (
	KindModule           PluginKind = "module"
	KindMaterialProvider PluginKind = "material-provider"
	KindDeployer         PluginKind = "deployer"
	KindApprovalProvider PluginKind = "approval-provider"
	KindCIProvider       PluginKind = "ci-provider"
	KindJobExecutor      PluginKind = "job-executor"
	KindObservability    PluginKind = "observability"
	KindDataSource       PluginKind = "datasource"
)

// UIContribution declares a trusted UI slot contribution (no executable code).
type UIContribution struct {
	Slot      string `yaml:"slot" json:"slot"`
	Component string `yaml:"component" json:"component"`
	Requires  string `yaml:"requires,omitempty" json:"requires,omitempty"`
}

type UIConfig struct {
	Contributions []UIContribution `yaml:"contributions,omitempty" json:"contributions,omitempty"`
}

// ProvidedMaterialType declares a material type owned by a plugin.
type ProvidedMaterialType struct {
	Type          string   `yaml:"type" json:"type"`
	SchemaVersion int      `yaml:"schemaVersion" json:"schemaVersion"`
	Actions       []string `yaml:"actions,omitempty" json:"actions,omitempty"`
	SchemaJSON    string   `yaml:"-" json:"-"`
}

// ConsumedMaterial declares what material types a plugin consumes.
type ConsumedMaterial struct {
	Name     string   `yaml:"name" json:"name"`
	Types    []string `yaml:"types" json:"types"`
	Required bool     `yaml:"required" json:"required"`
	Multiple bool     `yaml:"multiple,omitempty" json:"multiple,omitempty"`
}

// PluginDescriptor is pure, side-effect-free metadata describing a plugin.
type PluginDescriptor struct {
	ID           string                 `yaml:"id" json:"id"`
	Version      string                 `yaml:"version" json:"version"`
	Contract     string                 `yaml:"contract" json:"contract"`
	Kind         PluginKind             `yaml:"kind" json:"kind"`
	Requires     []string               `yaml:"requires,omitempty" json:"requires,omitempty"`
	Provides     []ProvidedMaterialType `yaml:"provides,omitempty" json:"provides,omitempty"`
	Consumes     []ConsumedMaterial     `yaml:"consumes,omitempty" json:"consumes,omitempty"`
	Roles        []string               `yaml:"roles" json:"roles"`
	Capabilities []string               `yaml:"capabilities,omitempty" json:"capabilities,omitempty"`
	Permissions  []string               `yaml:"permissions,omitempty" json:"permissions,omitempty"`
	UI           UIConfig               `yaml:"ui,omitempty" json:"ui,omitempty"`
	Required     bool                   `yaml:"-" json:"required,omitempty"`
}

// PluginState tracks the lifecycle state of a registered plugin.
type PluginState string

const (
	StateDisabled PluginState = "disabled"
	StateResolved PluginState = "resolved"
	StateStarted  PluginState = "started"
	StateDraining PluginState = "draining"
	StateStopped  PluginState = "stopped"
	StateFailed   PluginState = "failed"
)

// PluginMetrics reports runtime resource counters for zero-side-effect & leak verification.
type PluginMetrics struct {
	FactoryCalls atomic.Int64
	Connections  atomic.Int64
	ActiveTasks  atomic.Int64
	Timers       atomic.Int64
}

// PluginStatus is returned by admin diagnostics.
type PluginStatus struct {
	ID           string                 `json:"id"`
	Version      string                 `json:"version"`
	Contract     string                 `json:"contract"`
	Kind         PluginKind             `json:"kind"`
	Enabled      bool                   `json:"enabled"`
	RoleMatched  bool                   `json:"roleMatched"`
	State        PluginState            `json:"state"`
	Healthy      bool                   `json:"healthy"`
	ConfigEpoch  int                    `json:"configEpoch"`
	Capabilities []string               `json:"capabilities,omitempty"`
	Provides     []ProvidedMaterialType `json:"provides,omitempty"`
	FactoryCalls int64                  `json:"factoryCalls"`
	Connections  int64                  `json:"connections"`
	ActiveTasks  int64                  `json:"activeTasks"`
	Timers       int64                  `json:"timers"`
	LastError    string                 `json:"lastError,omitempty"`
	UI           UIConfig               `json:"ui,omitempty"`
}

// Plugin is the lifecycle contract implemented by instantiated plugins.
type Plugin interface {
	Register(ctx context.Context, host PluginHost) error
	Start(ctx context.Context) error
	Health(ctx context.Context) error
	Drain(ctx context.Context) error
	Stop(ctx context.Context) error
}

// PluginFactory provides pure metadata + validation and instantiates plugins only when enabled & role-matched.
type PluginFactory interface {
	Descriptor() PluginDescriptor
	ValidateConfig(settings map[string]any) error
	New(settings map[string]any) (Plugin, error)
}

// PluginHost exposes restricted platform capabilities to plugins during Register.
type PluginHost interface {
	Config() Config
	RegisterService(key string, impl any) error
	LookupService(key string) (any, bool)
	RegisterCleanup(pluginID string, fn func(context.Context) error)
	Metrics(pluginID string) *PluginMetrics
}

// PortRegistry is a lightweight thread-safe service registry inside the kernel.
type PortRegistry struct {
	mu       sync.RWMutex
	services map[string]any
}

func NewPortRegistry() *PortRegistry {
	return &PortRegistry{services: make(map[string]any)}
}

func (r *PortRegistry) Register(key string, impl any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.services[key]; exists {
		return NewError(ErrCodeConflict, fmt.Sprintf("port %q already registered", key))
	}
	r.services[key] = impl
	return nil
}

func (r *PortRegistry) Replace(key string, impl any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.services[key] = impl
}

func (r *PortRegistry) Lookup(key string) (any, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, ok := r.services[key]
	return v, ok
}

// Manager orchestrates plugin discovery, DAG resolution, lifecycle, drain, and stop.
type Manager struct {
	mu          sync.RWMutex
	cfg         Config
	ports       *PortRegistry
	factories   map[string]PluginFactory
	metrics     map[string]*PluginMetrics
	instances   map[string]Plugin
	states      map[string]PluginState
	lastErrors  map[string]string
	order       []string // topological start order
	cleanups    map[string][]func(context.Context) error
	configEpoch int
	draining    map[string]bool
	typeOwners  map[string]string // materialType -> pluginID
}

func NewManager(cfg Config, ports *PortRegistry) *Manager {
	if ports == nil {
		ports = NewPortRegistry()
	}
	epoch := cfg.Cluster.ConfigEpoch
	if epoch <= 0 {
		epoch = 1
	}
	return &Manager{
		cfg:         cfg,
		ports:       ports,
		factories:   make(map[string]PluginFactory),
		metrics:     make(map[string]*PluginMetrics),
		instances:   make(map[string]Plugin),
		states:      make(map[string]PluginState),
		lastErrors:  make(map[string]string),
		cleanups:    make(map[string][]func(context.Context) error),
		configEpoch: epoch,
		draining:    make(map[string]bool),
		typeOwners:  make(map[string]string),
	}
}

func (m *Manager) Config() Config {
	return m.cfg
}

func (m *Manager) RegisterService(key string, impl any) error {
	return m.ports.Register(key, impl)
}

func (m *Manager) LookupService(key string) (any, bool) {
	return m.ports.Lookup(key)
}

func (m *Manager) RegisterCleanup(pluginID string, fn func(context.Context) error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanups[pluginID] = append(m.cleanups[pluginID], fn)
}

func (m *Manager) Metrics(pluginID string) *PluginMetrics {
	m.mu.Lock()
	defer m.mu.Unlock()
	pm, ok := m.metrics[pluginID]
	if !ok {
		pm = &PluginMetrics{}
		m.metrics[pluginID] = pm
	}
	return pm
}

// RegisterFactory adds a trusted plugin factory without invoking New().
func (m *Manager) RegisterFactory(f PluginFactory) error {
	desc := f.Descriptor()
	if desc.ID == "" {
		return NewError(ErrCodeSchemaInvalid, "plugin descriptor id is required")
	}
	if desc.Contract == "" {
		return NewError(ErrCodeSchemaInvalid, fmt.Sprintf("plugin %q missing contract version", desc.ID))
	}
	if majorContract(desc.Contract) != majorContract(PluginContractV1) {
		return NewError(ErrCodeVersionConflict, fmt.Sprintf("plugin %q contract %q incompatible with kernel %q", desc.ID, desc.Contract, PluginContractV1))
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, exists := m.factories[desc.ID]; exists {
		return NewError(ErrCodeConflict, fmt.Sprintf("duplicate plugin id %q (existing version=%s, new version=%s)", desc.ID, existing.Descriptor().Version, desc.Version))
	}
	m.factories[desc.ID] = f
	m.metrics[desc.ID] = &PluginMetrics{}
	m.states[desc.ID] = StateDisabled
	return nil
}

func majorContract(c string) string {
	idx := strings.LastIndex(c, "/")
	if idx < 0 {
		return c
	}
	return c[:idx+1] + strings.Split(c[idx+1:], ".")[0]
}

// Resolve validates the enabled plugin set, dependencies, cycles, and material type conflicts.
func (m *Manager) Resolve() ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	enabledSet := make(map[string]bool, len(m.cfg.Plugins.Enabled))
	for _, id := range m.cfg.Plugins.Enabled {
		if _, ok := m.factories[id]; !ok {
			return nil, NewError(ErrCodeSchemaInvalid, fmt.Sprintf("unknown enabled plugin %q", id)).WithLocation("plugins.enabled", "", "")
		}
		enabledSet[id] = true
	}

	// Validate configs & material type uniqueness across enabled plugins
	typeOwners := make(map[string]string)
	for id := range enabledSet {
		f := m.factories[id]
		desc := f.Descriptor()
		if err := f.ValidateConfig(m.cfg.Plugins.Settings[id]); err != nil {
			return nil, WrapError(ErrCodeSchemaInvalid, fmt.Sprintf("plugin %q invalid config", id), err)
		}
		for _, dep := range desc.Requires {
			if _, known := m.factories[dep]; !known {
				return nil, NewError(ErrCodeSchemaInvalid, fmt.Sprintf("plugin %q requires unknown plugin %q", id, dep))
			}
			if !enabledSet[dep] {
				return nil, NewError(ErrCodeCapabilityDisabled, fmt.Sprintf("plugin %q requires disabled plugin %q (path: %s -> %s)", id, dep, id, dep))
			}
		}
		for _, prov := range desc.Provides {
			if owner, exists := typeOwners[prov.Type]; exists {
				return nil, NewError(ErrCodeConflict, fmt.Sprintf("material type %q conflict between plugins %q and %q", prov.Type, owner, id))
			}
			typeOwners[prov.Type] = id
		}
	}

	// Topological sort with cycle detection (DFS 3-color)
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	color := make(map[string]int, len(enabledSet))
	stack := make([]string, 0, len(enabledSet))
	order := make([]string, 0, len(enabledSet))

	enabledIDs := make([]string, 0, len(enabledSet))
	for id := range enabledSet {
		enabledIDs = append(enabledIDs, id)
	}
	sort.Strings(enabledIDs)

	var visit func(id string) error
	visit = func(id string) error {
		color[id] = visiting
		stack = append(stack, id)
		desc := m.factories[id].Descriptor()
		deps := append([]string(nil), desc.Requires...)
		sort.Strings(deps)
		for _, dep := range deps {
			switch color[dep] {
			case visiting:
				cycle := append(append([]string(nil), stack...), dep)
				return NewError(ErrCodeDependencyCycle, fmt.Sprintf("plugin dependency cycle detected: %s", strings.Join(cycle, " -> ")))
			case unvisited:
				if err := visit(dep); err != nil {
					return err
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[id] = visited
		order = append(order, id)
		return nil
	}

	for _, id := range enabledIDs {
		if color[id] == unvisited {
			if err := visit(id); err != nil {
				return nil, err
			}
		}
	}

	m.order = order
	m.typeOwners = typeOwners
	for _, id := range order {
		m.states[id] = StateResolved
	}
	return append([]string(nil), order...), nil
}

func (m *Manager) roleMatches(desc PluginDescriptor) bool {
	if len(desc.Roles) == 0 {
		return true
	}
	for _, pr := range desc.Roles {
		if m.cfg.HasRole(pr) {
			return true
		}
	}
	return false
}

// Start resolves, instantiates (only enabled + role-matched), registers, and starts plugins in topo order.
// On any failure, already started plugins are stopped in reverse order.
func (m *Manager) Start(ctx context.Context) error {
	order, err := m.Resolve()
	if err != nil {
		return err
	}

	started := make([]string, 0, len(order))
	rollback := func() {
		for i := len(started) - 1; i >= 0; i-- {
			id := started[i]
			_ = m.stopOne(ctx, id)
		}
	}

	for _, id := range order {
		m.mu.RLock()
		f := m.factories[id]
		pm := m.metrics[id]
		m.mu.RUnlock()
		desc := f.Descriptor()
		if !m.roleMatches(desc) {
			continue
		}
		settings := m.cfg.Plugins.Settings[id]
		inst, err := f.New(settings)
		pm.FactoryCalls.Add(1)
		if err != nil {
			m.setErr(id, err)
			rollback()
			return WrapError(ErrCodeInternal, fmt.Sprintf("instantiate plugin %q", id), err)
		}
		if err := inst.Register(ctx, m); err != nil {
			m.setErr(id, err)
			_ = inst.Stop(ctx)
			rollback()
			return WrapError(ErrCodeInternal, fmt.Sprintf("register plugin %q", id), err)
		}
		if err := inst.Start(ctx); err != nil {
			m.setErr(id, err)
			_ = inst.Stop(ctx)
			rollback()
			return WrapError(ErrCodeInternal, fmt.Sprintf("start plugin %q", id), err)
		}
		m.mu.Lock()
		m.instances[id] = inst
		m.states[id] = StateStarted
		m.lastErrors[id] = ""
		m.mu.Unlock()
		started = append(started, id)
	}
	return nil
}

func (m *Manager) setErr(id string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.states[id] = StateFailed
	m.lastErrors[id] = err.Error()
}

// DrainPlugin blocks new calls to the plugin, drains active work, and stops it while keeping history.
func (m *Manager) DrainPlugin(ctx context.Context, id string) ([]string, error) {
	m.mu.Lock()
	if _, ok := m.factories[id]; !ok {
		m.mu.Unlock()
		return nil, NewError(ErrCodeNotFound, fmt.Sprintf("plugin %q not found", id))
	}
	// Check enabled dependents
	var dependents []string
	for _, otherID := range m.order {
		if otherID == id {
			continue
		}
		st := m.states[otherID]
		if st == StateStopped || st == StateDisabled {
			continue
		}
		for _, dep := range m.factories[otherID].Descriptor().Requires {
			if dep == id {
				dependents = append(dependents, otherID)
			}
		}
	}
	m.draining[id] = true
	inst, hasInst := m.instances[id]
	if hasInst {
		m.states[id] = StateDraining
	}
	m.mu.Unlock()

	if hasInst {
		if err := inst.Drain(ctx); err != nil {
			return dependents, WrapError(ErrCodeInternal, fmt.Sprintf("drain plugin %q", id), err)
		}
		if err := m.stopOne(ctx, id); err != nil {
			return dependents, err
		}
	} else {
		m.mu.Lock()
		m.states[id] = StateStopped
		m.mu.Unlock()
	}
	return dependents, nil
}

func (m *Manager) stopOne(ctx context.Context, id string) error {
	m.mu.Lock()
	inst, ok := m.instances[id]
	cleanups := append([]func(context.Context) error(nil), m.cleanups[id]...)
	delete(m.cleanups, id)
	m.mu.Unlock()

	var firstErr error
	if ok {
		if err := inst.Stop(ctx); err != nil {
			firstErr = err
		}
	}
	for i := len(cleanups) - 1; i >= 0; i-- {
		if err := cleanups[i](ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	m.mu.Lock()
	delete(m.instances, id)
	m.states[id] = StateStopped
	m.mu.Unlock()
	return firstErr
}

// Stop gracefully drains and stops all started plugins in reverse topological order.
func (m *Manager) Stop(ctx context.Context) error {
	m.mu.RLock()
	order := append([]string(nil), m.order...)
	m.mu.RUnlock()

	var firstErr error
	for i := len(order) - 1; i >= 0; i-- {
		id := order[i]
		m.mu.RLock()
		inst, ok := m.instances[id]
		m.mu.RUnlock()
		if !ok {
			continue
		}
		m.mu.Lock()
		m.states[id] = StateDraining
		m.mu.Unlock()
		if err := inst.Drain(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
		if err := m.stopOne(ctx, id); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// IsEnabledAndActive returns true only if the plugin is enabled, started, and not draining.
func (m *Manager) IsEnabledAndActive(id string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.draining[id] {
		return false
	}
	return m.states[id] == StateStarted
}

// IsEnabled returns true if the plugin is in the resolved enabled list and not stopped/draining.
func (m *Manager) IsEnabled(id string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.draining[id] {
		return false
	}
	st := m.states[id]
	return st == StateResolved || st == StateStarted
}

// MaterialTypeOwner returns the owning plugin ID if a material type is active.
func (m *Manager) MaterialTypeOwner(typeID string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	owner, ok := m.typeOwners[typeID]
	if !ok {
		return "", false
	}
	if m.draining[owner] {
		return "", false
	}
	st := m.states[owner]
	if st == StateStopped || st == StateDisabled || st == StateFailed {
		return "", false
	}
	return owner, true
}

// Statuses returns full diagnostic statuses sorted by plugin ID.
func (m *Manager) Statuses(ctx context.Context) []PluginStatus {
	m.mu.RLock()
	ids := make([]string, 0, len(m.factories))
	for id := range m.factories {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	enabledSet := make(map[string]bool, len(m.cfg.Plugins.Enabled))
	for _, id := range m.cfg.Plugins.Enabled {
		enabledSet[id] = true
	}
	out := make([]PluginStatus, 0, len(ids))
	for _, id := range ids {
		f := m.factories[id]
		desc := f.Descriptor()
		pm := m.metrics[id]
		st := m.states[id]
		inst, hasInst := m.instances[id]
		lastErr := m.lastErrors[id]
		m.mu.RUnlock()

		healthy := false
		if hasInst && st == StateStarted {
			if err := inst.Health(ctx); err != nil {
				healthy = false
				lastErr = err.Error()
			} else {
				healthy = true
			}
		}

		out = append(out, PluginStatus{
			ID:           desc.ID,
			Version:      desc.Version,
			Contract:     desc.Contract,
			Kind:         desc.Kind,
			Enabled:      enabledSet[id] && st != StateStopped,
			RoleMatched:  m.roleMatches(desc),
			State:        st,
			Healthy:      healthy,
			ConfigEpoch:  m.configEpoch,
			Capabilities: desc.Capabilities,
			Provides:     desc.Provides,
			FactoryCalls: pm.FactoryCalls.Load(),
			Connections:  pm.Connections.Load(),
			ActiveTasks:  pm.ActiveTasks.Load(),
			Timers:       pm.Timers.Load(),
			LastError:    lastErr,
			UI:           desc.UI,
		})
		m.mu.RLock()
	}
	m.mu.RUnlock()
	return out
}

// EnabledUIContributions returns trusted UI contributions for active plugins only.
func (m *Manager) EnabledUIContributions() []UIContribution {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []UIContribution
	for _, id := range m.order {
		if m.draining[id] || m.states[id] != StateStarted {
			continue
		}
		out = append(out, m.factories[id].Descriptor().UI.Contributions...)
	}
	return out
}

// EnabledCapabilities returns capability IDs for active plugins only.
func (m *Manager) EnabledCapabilities() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	seen := make(map[string]bool)
	var out []string
	for _, id := range m.order {
		if m.draining[id] || m.states[id] != StateStarted {
			continue
		}
		for _, c := range m.factories[id].Descriptor().Capabilities {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	sort.Strings(out)
	return out
}

// EnabledMaterialTypes returns type IDs owned by active plugins.
func (m *Manager) EnabledMaterialTypes() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []string
	for t, owner := range m.typeOwners {
		if m.draining[owner] {
			continue
		}
		st := m.states[owner]
		if st == StateResolved || st == StateStarted {
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

// FactoryCalls returns how many times New() was invoked for a plugin ID.
func (m *Manager) FactoryCalls(id string) int64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if pm, ok := m.metrics[id]; ok {
		return pm.FactoryCalls.Load()
	}
	return 0
}
