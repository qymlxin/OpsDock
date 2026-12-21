package kernel

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config represents the unified OpsDock configuration schema v1 (A2).
type Config struct {
	SchemaVersion int             `yaml:"schemaVersion" json:"schemaVersion"`
	Profile       string          `yaml:"profile" json:"profile"` // local | server | server-test
	Edition       string          `yaml:"edition,omitempty" json:"edition,omitempty"` // personal | team | enterprise
	InstanceID    string          `yaml:"instanceId,omitempty" json:"instanceId,omitempty"`
	Roles         []string        `yaml:"roles" json:"roles"`
	HTTP          HTTPConfig      `yaml:"http" json:"http"`
	Storage       StorageConfig   `yaml:"storage" json:"storage"`
	Identity      IdentityConfig  `yaml:"identity" json:"identity"`
	Jobs          JobsConfig      `yaml:"jobs" json:"jobs"`
	Plugins       PluginsConfig   `yaml:"plugins" json:"plugins"`
	Sandbox       SandboxConfig   `yaml:"sandbox,omitempty" json:"sandbox,omitempty"`
	Cluster       ClusterConfig   `yaml:"cluster,omitempty" json:"cluster,omitempty"`
}

type HTTPConfig struct {
	Listen          string   `yaml:"listen" json:"listen"`
	AllowedOrigins  []string `yaml:"allowedOrigins,omitempty" json:"allowedOrigins,omitempty"`
	StaticDir       string   `yaml:"staticDir,omitempty" json:"staticDir,omitempty"`
	RateLimitPerMin int      `yaml:"rateLimitPerMin,omitempty" json:"rateLimitPerMin,omitempty"`
}

type StorageConfig struct {
	Driver  string `yaml:"driver" json:"driver"` // sqlite | postgres
	DataDir string `yaml:"dataDir,omitempty" json:"dataDir,omitempty"`
	DSNRef  string `yaml:"dsnRef,omitempty" json:"dsnRef,omitempty"`
	Blobs   string `yaml:"blobs,omitempty" json:"blobs,omitempty"`
}

type IdentityConfig struct {
	Provider    string `yaml:"provider" json:"provider"` // local-pairing | oidc | test-identity
	IssuerRef   string `yaml:"issuerRef,omitempty" json:"issuerRef,omitempty"`
	ClientIDRef string `yaml:"clientIdRef,omitempty" json:"clientIdRef,omitempty"`
}

type JobsConfig struct {
	Concurrency int `yaml:"concurrency" json:"concurrency"`
	LeaseSec    int `yaml:"leaseSec,omitempty" json:"leaseSec,omitempty"`
}

type PluginsConfig struct {
	Enabled  []string                  `yaml:"enabled,omitempty" json:"enabled"`
	Extra    []string                  `yaml:"extra,omitempty" json:"extra,omitempty"`
	Disable  []string                  `yaml:"disable,omitempty" json:"disable,omitempty"`
	Settings map[string]map[string]any `yaml:"settings,omitempty" json:"settings,omitempty"`
}

type SandboxConfig struct {
	StateDir string `yaml:"stateDir,omitempty" json:"stateDir,omitempty"`
}

type ClusterConfig struct {
	NodeID       string `yaml:"nodeId,omitempty" json:"nodeId,omitempty"`
	NetworkZone  string `yaml:"networkZone,omitempty" json:"networkZone,omitempty"`
	ConfigEpoch  int    `yaml:"configEpoch,omitempty" json:"configEpoch,omitempty"`
}

// CLIOverrides allows CLI flags to take highest precedence over env and YAML file.
type CLIOverrides struct {
	Roles      []string
	Listen     string
	DataDir    string
	StaticDir  string
	InstanceID string
	NodeID     string
	Edition    string
}

// LoadConfig reads YAML, applies OPSDOCK_ environment overrides, then CLI overrides, and validates.
func LoadConfig(path string, overrides CLIOverrides) (Config, error) {
	cfg := Config{
		SchemaVersion: 1,
		Jobs: JobsConfig{
			Concurrency: 1,
			LeaseSec:    30,
		},
	}

	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return cfg, WrapError(ErrCodeBadRequest, fmt.Sprintf("read config %s", path), err)
		}
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return cfg, WrapError(ErrCodeSchemaInvalid, fmt.Sprintf("parse config yaml %s", path), err)
		}
	}

	applyEnvOverrides(&cfg)
	applyCLIOverrides(&cfg, overrides)

	if len(cfg.Roles) == 0 && cfg.Edition != "" {
		cfg.Roles = []string{"api", "scheduler", "worker"}
	}
	if cfg.HTTP.Listen == "" && cfg.Edition != "" {
		if cfg.Profile == "local" {
			cfg.HTTP.Listen = "127.0.0.1:8080"
		} else {
			cfg.HTTP.Listen = "0.0.0.0:8080"
		}
	}
	if len(cfg.Plugins.Enabled) == 0 && cfg.Edition != "" {
		cfg.Plugins.Enabled = ExpandEditionPlugins(cfg.Edition, cfg.Profile)
	}
	if len(cfg.Plugins.Extra) > 0 || len(cfg.Plugins.Disable) > 0 {
		cfg.Plugins.Enabled = mergePluginLists(cfg.Plugins.Enabled, cfg.Plugins.Extra, cfg.Plugins.Disable)
	}

	if cfg.InstanceID == "" {
		if cfg.Profile == "local" {
			cfg.InstanceID = "local-01"
		} else {
			cfg.InstanceID = "server-01"
		}
	}
	if cfg.Jobs.LeaseSec <= 0 {
		cfg.Jobs.LeaseSec = 30
	}
	if cfg.Cluster.NodeID == "" {
		host, _ := os.Hostname()
		if host == "" {
			host = "node"
		}
		cfg.Cluster.NodeID = fmt.Sprintf("%s-%d", host, os.Getpid())
	}
	if cfg.Storage.Driver == "sqlite" && cfg.Storage.DataDir != "" {
		if abs, err := filepath.Abs(cfg.Storage.DataDir); err == nil {
			cfg.Storage.DataDir = abs
		}
	}
	if cfg.Sandbox.StateDir == "" && cfg.Storage.DataDir != "" {
		cfg.Sandbox.StateDir = filepath.Join(cfg.Storage.DataDir, "sandbox")
	}

	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("OPSDOCK_PROFILE"); v != "" {
		cfg.Profile = v
	}
	if v := os.Getenv("OPSDOCK_EDITION"); v != "" {
		cfg.Edition = v
	}
	if v := os.Getenv("OPSDOCK_INSTANCE_ID"); v != "" {
		cfg.InstanceID = v
	}
	if v := os.Getenv("OPSDOCK_ROLES"); v != "" {
		cfg.Roles = splitCSV(v)
	}
	if v := os.Getenv("OPSDOCK_HTTP_LISTEN"); v != "" {
		cfg.HTTP.Listen = v
	}
	if v := os.Getenv("OPSDOCK_STORAGE_DRIVER"); v != "" {
		cfg.Storage.Driver = v
	}
	if v := os.Getenv("OPSDOCK_STORAGE_DATA_DIR"); v != "" {
		cfg.Storage.DataDir = v
	}
	if v := os.Getenv("OPSDOCK_STORAGE_DSN_REF"); v != "" {
		cfg.Storage.DSNRef = v
	}
	if v := os.Getenv("OPSDOCK_IDENTITY_PROVIDER"); v != "" {
		cfg.Identity.Provider = v
	}
	if v := os.Getenv("OPSDOCK_JOBS_CONCURRENCY"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.Jobs.Concurrency = n
		}
	}
	if v := os.Getenv("OPSDOCK_PLUGINS_ENABLED"); v != "" {
		cfg.Plugins.Enabled = splitCSV(v)
	}
	if v := os.Getenv("OPSDOCK_PLUGINS_EXTRA"); v != "" {
		cfg.Plugins.Extra = splitCSV(v)
	}
	if v := os.Getenv("OPSDOCK_PLUGINS_DISABLE"); v != "" {
		cfg.Plugins.Disable = splitCSV(v)
	}
	if v := os.Getenv("OPSDOCK_SANDBOX_STATE_DIR"); v != "" {
		cfg.Sandbox.StateDir = v
	}
	if v := os.Getenv("OPSDOCK_NODE_ID"); v != "" {
		cfg.Cluster.NodeID = v
	}
	if v := os.Getenv("OPSDOCK_NETWORK_ZONE"); v != "" {
		cfg.Cluster.NetworkZone = v
	}
	if v := os.Getenv("OPSDOCK_HTTP_STATIC_DIR"); v != "" {
		cfg.HTTP.StaticDir = v
	}
}

func applyCLIOverrides(cfg *Config, o CLIOverrides) {
	if len(o.Roles) > 0 {
		cfg.Roles = o.Roles
	}
	if o.Listen != "" {
		cfg.HTTP.Listen = o.Listen
	}
	if o.DataDir != "" {
		cfg.Storage.DataDir = o.DataDir
		if cfg.Sandbox.StateDir == "" {
			cfg.Sandbox.StateDir = filepath.Join(o.DataDir, "sandbox")
		}
	}
	if o.StaticDir != "" {
		cfg.HTTP.StaticDir = o.StaticDir
	}
	if o.InstanceID != "" {
		cfg.InstanceID = o.InstanceID
	}
	if o.NodeID != "" {
		cfg.Cluster.NodeID = o.NodeID
	}
	if o.Edition != "" {
		cfg.Edition = o.Edition
	}
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// Validate checks schema, role names, storage boundaries, and production security invariants.
func (c Config) Validate() error {
	if c.SchemaVersion != 1 {
		return NewError(ErrCodeSchemaInvalid, "unsupported schemaVersion; expected 1").WithLocation("schemaVersion", "", "")
	}
	switch c.Profile {
	case "local", "server", "server-test":
	default:
		return NewError(ErrCodeSchemaInvalid, "profile must be local, server, or server-test").WithLocation("profile", "", "")
	}
	if c.Edition != "" {
		switch c.Edition {
		case "personal", "team", "enterprise":
		default:
			return NewError(ErrCodeSchemaInvalid, "edition must be personal, team, or enterprise").WithLocation("edition", "", "")
		}
	}
	if len(c.Roles) == 0 {
		return NewError(ErrCodeSchemaInvalid, "at least one role is required").WithLocation("roles", "", "")
	}
	for _, r := range c.Roles {
		switch r {
		case "api", "scheduler", "worker":
		default:
			return NewError(ErrCodeSchemaInvalid, fmt.Sprintf("unknown role %q", r)).WithLocation("roles", "", "")
		}
	}
	switch c.Storage.Driver {
	case "sqlite":
		if c.Storage.DataDir == "" {
			return NewError(ErrCodeSchemaInvalid, "storage.dataDir is required for sqlite").WithLocation("storage.dataDir", "", "")
		}
	case "postgres":
		if c.Storage.DSNRef == "" {
			return NewError(ErrCodeSchemaInvalid, "storage.dsnRef is required for postgres").WithLocation("storage.dsnRef", "", "")
		}
		if !strings.HasPrefix(c.Storage.DSNRef, "env:") && !strings.HasPrefix(c.Storage.DSNRef, "file:") {
			return NewError(ErrCodeSchemaInvalid, "storage.dsnRef must be a secret reference (env:... or file:...), never a plaintext DSN").WithLocation("storage.dsnRef", "", "")
		}
	default:
		return NewError(ErrCodeSchemaInvalid, "storage.driver must be sqlite or postgres").WithLocation("storage.driver", "", "")
	}
	if c.Profile == "server" && c.Identity.Provider == "test-identity" {
		return NewError(ErrCodeForbidden, "test-identity is strictly forbidden in profile=server").WithLocation("identity.provider", "", "")
	}
	if c.Profile == "server" && c.HasPlugin("approval.sandbox") {
		return NewError(ErrCodeForbidden, "approval.sandbox is strictly forbidden in profile=server").WithLocation("plugins.enabled", "", "")
	}
	if c.Jobs.Concurrency <= 0 {
		return NewError(ErrCodeSchemaInvalid, "jobs.concurrency must be >= 1").WithLocation("jobs.concurrency", "", "")
	}
	return nil
}

func (c Config) HasRole(role string) bool {
	for _, r := range c.Roles {
		if r == role {
			return true
		}
	}
	return false
}

func (c Config) HasPlugin(id string) bool {
	for _, p := range c.Plugins.Enabled {
		if p == id {
			return true
		}
	}
	return false
}

// ExpandEditionPlugins returns the canonical plugin ID set for a declarative edition tier.
// When profile == "server", sandbox-only plugins (such as approval.sandbox) are omitted automatically.
func ExpandEditionPlugins(edition, profile string) []string {
	personal := []string{
		"edition", "catalog", "materials", "templates", "releases",
		"artifact.oci", "config.yaml", "template.docker",
		"deploy.sandbox", "deploy.docker", "deploy.systemd", "deploy.pm2",
		"ops", "job.shell", "ci.builtin",
	}
	teamExtra := []string{
		"approvals", "template.kubernetes", "db.migration",
		"database", "datasource.sqlite", "datasource.postgres",
		"access", "gateway", "governance", "insights", "datasource.redis",
		"opsgov", "rbacconsole", "quota",
	}
	enterpriseExtra := []string{
		"example.model", "cloudops", "cloud.s3", "edgeauto", "ecosystem",
		"gpu.inventory", "gpu.quota", "gpu.telemetry",
	}

	var base []string
	switch strings.ToLower(strings.TrimSpace(edition)) {
	case "personal":
		base = append(base, personal...)
	case "team":
		base = append(base, personal...)
		base = append(base, teamExtra...)
		if profile != "server" {
			base = append(base, "approval.sandbox")
		}
	case "enterprise":
		base = append(base, personal...)
		base = append(base, teamExtra...)
		base = append(base, enterpriseExtra...)
		if profile != "server" {
			base = append(base, "approval.sandbox")
		}
	}
	return base
}

func mergePluginLists(base, extra, disable []string) []string {
	disabled := make(map[string]struct{}, len(disable))
	for _, d := range disable {
		if t := strings.TrimSpace(d); t != "" {
			disabled[t] = struct{}{}
		}
	}
	seen := make(map[string]struct{}, len(base)+len(extra))
	out := make([]string, 0, len(base)+len(extra))
	add := func(items []string) {
		for _, item := range items {
			t := strings.TrimSpace(item)
			if t == "" {
				continue
			}
			if _, drop := disabled[t]; drop {
				continue
			}
			if _, ok := seen[t]; ok {
				continue
			}
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	add(base)
	add(extra)
	return out
}

// Redacted returns a secret-safe copy suitable for logs and `opsdock config check` output.
func (c Config) Redacted() Config {
	cp := c
	if cp.Storage.DSNRef != "" && !strings.HasPrefix(cp.Storage.DSNRef, "env:") && !strings.HasPrefix(cp.Storage.DSNRef, "file:") {
		cp.Storage.DSNRef = "[REDACTED]"
	}
	if cp.Plugins.Settings != nil {
		clean := make(map[string]map[string]any, len(cp.Plugins.Settings))
		for k, m := range cp.Plugins.Settings {
			cm := make(map[string]any, len(m))
			for sk, sv := range m {
				lower := strings.ToLower(sk)
				if strings.Contains(lower, "secret") || strings.Contains(lower, "token") || strings.Contains(lower, "password") || strings.Contains(lower, "key") {
					if str, ok := sv.(string); ok && (strings.HasPrefix(str, "env:") || strings.HasPrefix(str, "file:")) {
						cm[sk] = str
					} else {
						cm[sk] = "[REDACTED]"
					}
				} else {
					cm[sk] = sv
				}
			}
			clean[k] = cm
		}
		cp.Plugins.Settings = clean
	}
	return cp
}
