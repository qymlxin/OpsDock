package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/edition"
	"example.com/opsdock/internal/platform/identity"
	"example.com/opsdock/internal/platform/secrets"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "version":
		fmt.Printf("%s (%s) %s\n", kernel.AppName, kernel.AppNameZH, kernel.Version)
	case "config":
		if len(args) == 0 || args[0] != "check" {
			fmt.Fprintln(os.Stderr, "usage: opsdock config check --config <file>")
			os.Exit(2)
		}
		err = runConfigCheck(args[1:])
	case "plugins":
		if len(args) == 0 || args[0] != "list" {
			fmt.Fprintln(os.Stderr, "usage: opsdock plugins list --config <file>")
			os.Exit(2)
		}
		err = runPluginsList(args[1:])
	case "edition":
		if len(args) == 0 || args[0] != "show" {
			fmt.Fprintln(os.Stderr, "usage: opsdock edition show --config <file> [--edition personal|team|enterprise]")
			os.Exit(2)
		}
		err = runEditionShow(args[1:])
	case "migrate":
		err = runMigrate(args)
	case "start":
		err = runStart(args)
	case "backup":
		err = runBackup(args)
	case "restore":
		err = runRestore(args)
	case "-h", "--help", "help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", cmd)
		printUsage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", secrets.Scrub(err.Error()))
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`OpsDock (运维坞) - One Core. Endless Possibilities.

Usage:
  opsdock config check --config <file>
  opsdock plugins list --config <file>
  opsdock edition show --config <file> [--edition personal|team|enterprise]
  opsdock migrate --config <file>
  opsdock start --config <file> [--edition personal|team|enterprise] [--roles api,scheduler,worker] [--listen addr] [--data-dir dir] [--sidecar-handshake]
  opsdock backup --config <file> --out <path>
  opsdock restore --config <file> --in <path>
  opsdock version`)
}

func parseCommonFlags(name string, args []string) (string, kernel.CLIOverrides, bool, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	cfgPath := fs.String("config", "", "path to YAML config")
	rolesStr := fs.String("roles", "", "comma-separated roles override (api,scheduler,worker)")
	listen := fs.String("listen", "", "http listen addr override")
	dataDir := fs.String("data-dir", "", "storage dataDir override")
	staticDir := fs.String("static-dir", "", "optional built web UI directory (defaults to ./web beside binary if present)")
	instanceID := fs.String("instance-id", "", "instanceId override")
	nodeID := fs.String("node-id", "", "cluster nodeId override")
	editionFlag := fs.String("edition", "", "edition override (personal|team|enterprise)")
	sidecar := fs.Bool("sidecar-handshake", false, "emit private JSON handshake line on stdout for Tauri sidecar")
	if err := fs.Parse(args); err != nil {
		return "", kernel.CLIOverrides{}, false, err
	}
	var roles []string
	if *rolesStr != "" {
		for _, r := range strings.Split(*rolesStr, ",") {
			if t := strings.TrimSpace(r); t != "" {
				roles = append(roles, t)
			}
		}
	}
	return *cfgPath, kernel.CLIOverrides{
		Roles:      roles,
		Listen:     *listen,
		DataDir:    *dataDir,
		StaticDir:  *staticDir,
		InstanceID: *instanceID,
		NodeID:     *nodeID,
		Edition:    *editionFlag,
	}, *sidecar, nil
}

func runEditionShow(args []string) error {
	cfgPath, ov, _, err := parseCommonFlags("edition show", args)
	if err != nil {
		return err
	}
	cfg, err := kernel.LoadConfig(cfgPath, ov)
	if err != nil {
		return err
	}
	ed := cfg.Edition
	if ed == "" {
		ed = edition.TierEnterprise
	}
	cat := edition.DefaultCatalog()
	included := make([]string, 0, len(cat))
	rank := map[string]int{edition.TierPersonal: 1, edition.TierTeam: 2, edition.TierEnterprise: 3}
	for _, item := range cat {
		if item.DefaultEnabled && rank[ed] >= rank[item.MinEdition] {
			included = append(included, item.Key)
		}
	}
	out := map[string]any{
		"instanceId":       cfg.InstanceID,
		"profile":          cfg.Profile,
		"edition":          ed,
		"enabledPlugins":   len(cfg.Plugins.Enabled),
		"includedFeatures": included,
		"featureCount":     len(included),
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
	return nil
}

func runConfigCheck(args []string) error {
	cfgPath, ov, _, err := parseCommonFlags("config check", args)
	if err != nil {
		return err
	}
	cfg, err := kernel.LoadConfig(cfgPath, ov)
	if err != nil {
		return err
	}
	if cfg.HTTP.StaticDir == "" {
		if exe, err := os.Executable(); err == nil {
			cand := filepath.Join(filepath.Dir(exe), "web")
			if _, err := os.Stat(filepath.Join(cand, "index.html")); err == nil {
				cfg.HTTP.StaticDir = cand
			}
		}
	}
	// Resolve plugin dependency DAG without calling New().
	mgr := kernel.NewManager(cfg, kernel.NewPortRegistry())
	for _, f := range bootstrap.AllFactories() {
		if err := mgr.RegisterFactory(f); err != nil {
			return err
		}
	}
	order, err := mgr.Resolve()
	if err != nil {
		return err
	}
	out := map[string]any{
		"status":         "ok",
		"config":         cfg.Redacted(),
		"resolvedPlugins": order,
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func runPluginsList(args []string) error {
	cfgPath, ov, _, err := parseCommonFlags("plugins list", args)
	if err != nil {
		return err
	}
	cfg, err := kernel.LoadConfig(cfgPath, ov)
	if err != nil {
		return err
	}
	if cfg.HTTP.StaticDir == "" {
		if exe, err := os.Executable(); err == nil {
			cand := filepath.Join(filepath.Dir(exe), "web")
			if _, err := os.Stat(filepath.Join(cand, "index.html")); err == nil {
				cfg.HTTP.StaticDir = cand
			}
		}
	}
	mgr := kernel.NewManager(cfg, kernel.NewPortRegistry())
	for _, f := range bootstrap.AllFactories() {
		if err := mgr.RegisterFactory(f); err != nil {
			return err
		}
	}
	_, _ = mgr.Resolve()
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"plugins": mgr.Statuses(context.Background()),
	})
}

func runMigrate(args []string) error {
	cfgPath, ov, _, err := parseCommonFlags("migrate", args)
	if err != nil {
		return err
	}
	cfg, err := kernel.LoadConfig(cfgPath, ov)
	if err != nil {
		return err
	}
	if cfg.HTTP.StaticDir == "" {
		if exe, err := os.Executable(); err == nil {
			cand := filepath.Join(filepath.Dir(exe), "web")
			if _, err := os.Stat(filepath.Join(cand, "index.html")); err == nil {
				cfg.HTTP.StaticDir = cand
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	sec := secrets.NewStore()
	if opener, ok := bootstrap.StoreOpeners[cfg.Storage.Driver]; ok {
		st, err := opener(ctx, cfg, sec)
		if err != nil {
			return err
		}
		defer st.Close()
		if err := st.Migrate(ctx); err != nil {
			return err
		}
		fmt.Printf("migration complete (driver=%s)\n", cfg.Storage.Driver)
		return nil
	}
	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		return err
	}
	defer app.Stop(ctx)
	fmt.Printf("migration complete (driver=%s)\n", cfg.Storage.Driver)
	return nil
}

func runStart(args []string) error {
	cfgPath, ov, sidecarHandshake, err := parseCommonFlags("start", args)
	if err != nil {
		return err
	}
	cfg, err := kernel.LoadConfig(cfgPath, ov)
	if err != nil {
		return err
	}
	if cfg.HTTP.StaticDir == "" {
		if exe, err := os.Executable(); err == nil {
			cand := filepath.Join(filepath.Dir(exe), "web")
			if _, err := os.Stat(filepath.Join(cand, "index.html")); err == nil {
				cfg.HTTP.StaticDir = cand
			}
		}
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	app, err := bootstrap.NewApp(ctx, cfg, logger)
	if err != nil {
		return err
	}
	if err := app.Start(ctx); err != nil {
		_ = app.Stop(context.Background())
		return err
	}

	if sidecarHandshake {
		pairingCode := ""
		if cfg.Identity.Provider == "local-pairing" {
			pairingCode, _ = app.Identity.RotatePairingToken()
		}
		hs, _ := json.Marshal(map[string]any{
			"event":       "opsdock.ready",
			"instanceId":  cfg.InstanceID,
			"version":     kernel.Version,
			"profile":     cfg.Profile,
			"baseUrl":     app.BaseURL(),
			"pairingCode": pairingCode,
		})
		fmt.Println(string(hs))
	} else {
		attrs := []any{
			"instanceId", cfg.InstanceID,
			"profile", cfg.Profile,
			"roles", cfg.Roles,
			"storage", cfg.Storage.Driver,
		}
		if u := app.BaseURL(); u != "" {
			attrs = append(attrs, "url", u)
		}
		if cfg.Identity.Provider == "local-pairing" {
			attrs = append(attrs, "pairingFile", identity.PairingFilePath(cfg.Storage.DataDir))
		}
		logger.Info("opsdock started", attrs...)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	logger.Info("opsdock shutting down")
	stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer stopCancel()
	return app.Stop(stopCtx)
}

func runBackup(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "path to YAML config")
	outPath := fs.String("out", "", "output backup file path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *outPath == "" {
		return fmt.Errorf("--out is required")
	}
	cfg, err := kernel.LoadConfig(*cfgPath, kernel.CLIOverrides{})
	if err != nil {
		return err
	}
	return bootstrap.RunBackup(context.Background(), cfg, *outPath)
}

func runRestore(args []string) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "path to YAML config")
	inPath := fs.String("in", "", "input backup file path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *inPath == "" {
		return fmt.Errorf("--in is required")
	}
	cfg, err := kernel.LoadConfig(*cfgPath, kernel.CLIOverrides{})
	if err != nil {
		return err
	}
	return bootstrap.RunRestore(context.Background(), cfg, *inPath)
}
