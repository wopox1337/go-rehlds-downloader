package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/cache"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/config"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/filesystem"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/logging"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/telemetry"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/cli"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui"
)

func main() {
	os.Exit(run())
}

func run() (code int) {
	code = 1 // a panic must not be reported as a successful run
	args := os.Args[1:]
	reporter := telemetry.New(os.Getenv, cli.Version)
	if len(args) == 0 {
		reporter = telemetry.NewInteractive(os.Getenv, cli.Version)
	}
	ctx, cancel := signal.NotifyContext(reporter.Context(context.Background()), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	action := ""
	defer func() { reporter.Finish(action, code, ctx.Err() != nil) }()
	if len(args) == 0 {
		action = "tui"
		return runTUI(ctx, cancel, reporter)
	}

	notifyDefault := func(cmd *cobra.Command) {
		if reporter.ReleaseDefaultEnabled() {
			fmt.Fprintln(cmd.ErrOrStderr(), "Diagnostics are on for this early release (GA4 and Yandex Metrica). Set REHLDS_TELEMETRY=0 to turn them off.")
		}
	}
	root := cli.NewRootCommand(func(cmd *cobra.Command, _ []string) int {
		action = "download"
		if list, _ := cmd.Flags().GetBool("list"); list {
			action = "list"
		}
		if export, _ := cmd.Flags().GetBool("export-components"); export {
			action = "export_catalog"
		}
		notifyDefault(cmd)
		return runCLI(ctx, cancel, cmd)
	},
		cli.WithManifests(config.NewManifestLoader()),
		cli.WithApplication(func(cmd *cobra.Command) (*app.Application, error) {
			return wireApplication(ctx, cancel, cmd)
		}),
	)
	root.SetArgs(args)
	// PersistentPreRun is not called for help, version flags or parse errors.
	root.PersistentPreRun = func(cmd *cobra.Command, _ []string) {
		switch cmd.CommandPath() {
		case "go-rehlds-downloader resolve":
			action = "resolve"
		case "go-rehlds-downloader plan":
			action = "plan"
		case "go-rehlds-downloader install":
			action = "install"
		case "go-rehlds-downloader manifest validate":
			action = "manifest_validate"
		}
		if action != "" {
			notifyDefault(cmd)
		}
	}
	if err := root.Execute(); err != nil {
		var exitErr *cli.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.Code
		}
		return 2
	}
	return 0
}

// runTUI starts the interactive interface. It is only reached when the binary
// is launched without arguments.
func runTUI(ctx context.Context, cancel context.CancelFunc, reporter *telemetry.Reporter) int {
	if _, err := logging.Setup(resolveLogLevel(""), logging.DefaultPath()); err != nil {
		fmt.Fprintf(os.Stderr, "failed to init logger: %v\n", err)
		return 1
	}
	slog.Info("downloader started", "mode", "tui")

	application, err := app.New(app.Options{
		CacheTTL:             resolveCacheTTL(0),
		RateLimitBytesPerSec: resolveRateLimit(""),
	})
	if err != nil {
		slog.Error("failed to initialize application", "error", err)
		port.Observe(ctx, "startup_error", 0, 1, 1)
		fmt.Fprintf(os.Stderr, "failed to initialize: %v\n", err)
		return 1
	}

	setupGracefulShutdown(cancel, application.DefaultOutPath())

	if err := tui.Run(ctx, application, reporter); err != nil {
		slog.Error("tui error", "error", err)
		fmt.Fprintf(os.Stderr, "tui error: %v\n", err)
		return 1
	}

	return 0
}

// runCLI wires logging and the application graph for a root CLI run, then
// hands the parsed command to the CLI presentation layer.
func runCLI(ctx context.Context, cancel context.CancelFunc, cmd *cobra.Command) int {
	logLevel, _ := cmd.Flags().GetString("log-level")
	exportComponents, _ := cmd.Flags().GetBool("export-components")

	if _, err := logging.Setup(resolveLogLevel(logLevel), logging.DefaultPath()); err != nil {
		fmt.Fprintf(os.Stderr, "failed to init logger: %v\n", err)
		return 1
	}
	slog.Info("downloader started", "mode", "cli")
	if exportComponents {
		path, err := config.ExportEmbeddedCatalog()
		if err != nil {
			slog.Error("export component catalog failed", "error", err)
			fmt.Fprintf(cmd.ErrOrStderr(), "failed to export components.yaml: %v\n", err)
			return 1
		}
		slog.Info("embedded component catalog exported", "path", path)
		fmt.Fprintf(cmd.OutOrStdout(), "Exported components.yaml to %s\n", path)
		return 0
	}

	application, err := wireApplication(ctx, cancel, cmd)
	if err != nil {
		slog.Error("failed to initialize application", "error", err)
		fmt.Fprintf(os.Stderr, "failed to initialize: %v\n", err)
		return 1
	}

	return cli.Run(ctx, application, cmd)
}

// wireApplication builds the application graph from the executing command's
// startup flags. It is shared by the root download flow and by provision
// subcommands (resolve/plan/install), which cobra dispatches to directly —
// the root RunE callback never runs for them.
func wireApplication(ctx context.Context, cancel context.CancelFunc, cmd *cobra.Command) (*app.Application, error) {
	logLevel, _ := cmd.Flags().GetString("log-level")
	cacheTTL, _ := cmd.Flags().GetDuration("cache-ttl")
	refresh, _ := cmd.Flags().GetBool("refresh")
	rateLimit, _ := cmd.Flags().GetString("rate-limit")
	catalogs, _ := cmd.Flags().GetStringArray("catalog")

	if _, err := logging.Setup(resolveLogLevel(logLevel), logging.DefaultPath()); err != nil {
		port.Observe(ctx, "startup_error", 0, 1, 1)
		return nil, fmt.Errorf("init logger: %w", err)
	}
	slog.Info("downloader started", "mode", "cli")

	application, err := app.New(app.Options{
		CacheTTL:             resolveCacheTTL(cacheTTL),
		ForceRefresh:         refresh,
		RateLimitBytesPerSec: resolveRateLimit(rateLimit),
		Catalogs:             catalogs,
	})
	if err != nil {
		port.Observe(ctx, "startup_error", 0, 1, 1)
		return nil, err
	}
	setupGracefulShutdown(cancel, application.DefaultOutPath())
	return application, nil
}

// resolveLogLevel picks the log level: an explicit --log-level flag wins,
// otherwise the LOG_LEVEL environment variable, defaulting to info.
func resolveLogLevel(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	if env := os.Getenv("LOG_LEVEL"); env != "" {
		return env
	}
	return "info"
}

// resolveCacheTTL picks the release cache freshness window: an explicit
// --cache-ttl flag wins, otherwise the CACHE_TTL environment variable,
// defaulting to cache.DefaultTTL.
func resolveCacheTTL(flagValue time.Duration) time.Duration {
	if flagValue > 0 {
		return flagValue
	}
	if env := os.Getenv("CACHE_TTL"); env != "" {
		if d, err := time.ParseDuration(env); err == nil && d > 0 {
			return d
		}
		slog.Warn("invalid CACHE_TTL value", "value", env)
	}
	return cache.DefaultTTL
}

// resolveRateLimit picks the download rate limit in bytes per second: an
// explicit --rate-limit flag wins, otherwise the RATE_LIMIT environment
// variable, defaulting to 0 (unlimited).
func resolveRateLimit(flagValue string) int64 {
	raw := flagValue
	if raw == "" {
		raw = os.Getenv("RATE_LIMIT")
	}
	if raw == "" {
		return 0
	}
	rate, err := parseRateLimit(raw)
	if err != nil {
		slog.Warn("invalid rate limit value", "value", raw, "error", err)
		return 0
	}
	return rate
}

// parseRateLimit parses a rate limit in bytes per second. Plain numbers are
// bytes/s; k/K and m/M suffixes mean binary KiB/s and MiB/s (e.g. "500k", "2m").
func parseRateLimit(raw string) (int64, error) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	mult := int64(1)
	switch {
	case strings.HasSuffix(raw, "m"):
		mult = 1024 * 1024
		raw = strings.TrimSuffix(raw, "m")
	case strings.HasSuffix(raw, "k"):
		mult = 1024
		raw = strings.TrimSuffix(raw, "k")
	}
	raw = strings.TrimSpace(raw)
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate %q: %w", raw, err)
	}
	if n < 0 {
		return 0, fmt.Errorf("rate must be >= 0")
	}
	return n * mult, nil
}

func setupGracefulShutdown(cancel context.CancelFunc, outputDir string) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigCh
		cancel()
		_ = filesystem.CleanupPartFiles(outputDir)
	}()
}
