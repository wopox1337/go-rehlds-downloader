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
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/cache"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/config"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/filesystem"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/logging"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/cli"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui"
)

func main() {
	os.Exit(run())
}

func run() int {
	args := os.Args[1:]
	if len(args) == 0 {
		return runTUI()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// CLI mode: any argument or flag → cobra parses and executes it.
	root := cli.NewRootCommand(func(cmd *cobra.Command, _ []string) int {
		return runCLI(ctx, cancel, cmd)
	}, config.NewManifestLoader())
	root.SetArgs(args)

	if err := root.Execute(); err != nil {
		var exitErr *cli.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.Code
		}
		// Flag/usage errors were already reported by cobra to stderr.
		return 2
	}
	return 0
}

// runTUI starts the interactive interface. It is only reached when the binary
// is launched without arguments.
func runTUI() int {
	if _, err := logging.Setup(resolveLogLevel(""), logging.DefaultPath); err != nil {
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
		fmt.Fprintf(os.Stderr, "failed to initialize: %v\n", err)
		return 1
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	setupGracefulShutdown(cancel, application.DefaultOutPath())

	if err := tui.Run(ctx, application); err != nil {
		slog.Error("tui error", "error", err)
		fmt.Fprintf(os.Stderr, "tui error: %v\n", err)
		return 1
	}

	return 0
}

// runCLI wires logging and the application graph for a CLI run, then hands the
// parsed command to the CLI presentation layer.
func runCLI(ctx context.Context, cancel context.CancelFunc, cmd *cobra.Command) int {
	logLevel, _ := cmd.Flags().GetString("log-level")
	cacheTTL, _ := cmd.Flags().GetDuration("cache-ttl")
	refresh, _ := cmd.Flags().GetBool("refresh")
	rateLimit, _ := cmd.Flags().GetString("rate-limit")
	exportComponents, _ := cmd.Flags().GetBool("export-components")
	catalogs, _ := cmd.Flags().GetStringArray("catalog")

	if _, err := logging.Setup(resolveLogLevel(logLevel), logging.DefaultPath); err != nil {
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

	application, err := app.New(app.Options{
		CacheTTL:             resolveCacheTTL(cacheTTL),
		ForceRefresh:         refresh,
		RateLimitBytesPerSec: resolveRateLimit(rateLimit),
		Catalogs:             catalogs,
	})
	if err != nil {
		slog.Error("failed to initialize application", "error", err)
		fmt.Fprintf(os.Stderr, "failed to initialize: %v\n", err)
		return 1
	}

	setupGracefulShutdown(cancel, application.DefaultOutPath())

	return cli.Run(ctx, application, cmd)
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
