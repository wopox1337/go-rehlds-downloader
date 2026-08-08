package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/cache"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/filesystem"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/logging"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/cli"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui"
)

func main() {
	os.Exit(run())
}

func run() int {
	if _, err := logging.Setup(resolveLogLevel(os.Args[1:]), logging.DefaultPath); err != nil {
		fmt.Fprintf(os.Stderr, "failed to init logger: %v\n", err)
		return 1
	}

	mode := "tui"
	if len(os.Args) > 1 {
		mode = "cli"
	}
	slog.Info("downloader started", "mode", mode)

	application, err := app.New(app.Options{
		CacheTTL:     resolveCacheTTL(os.Args[1:]),
		ForceRefresh: hasRefresh(os.Args[1:]),
	})
	if err != nil {
		slog.Error("failed to initialize application", "error", err)
		fmt.Fprintf(os.Stderr, "failed to initialize: %v\n", err)
		return 1
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	setupGracefulShutdown(cancel, application.DefaultOutPath)

	// CLI mode: any arguments or flags → non-interactive execution.
	if mode == "cli" {
		return cli.Run(ctx, application, os.Args[1:])
	}

	// TUI mode: no arguments → interactive interface.
	if err := tui.Run(ctx, application); err != nil {
		slog.Error("tui error", "error", err)
		fmt.Fprintf(os.Stderr, "tui error: %v\n", err)
		return 1
	}

	return 0
}

// resolveLogLevel picks the log level: an explicit --log-level argument wins,
// otherwise the LOG_LEVEL environment variable, defaulting to info.
func resolveLogLevel(args []string) string {
	for _, arg := range args {
		if v, ok := strings.CutPrefix(arg, "--log-level="); ok {
			return v
		}
	}
	if env := os.Getenv("LOG_LEVEL"); env != "" {
		return env
	}
	return "info"
}

// resolveCacheTTL picks the release cache freshness window: an explicit
// --cache-ttl argument wins, otherwise the CACHE_TTL environment variable,
// defaulting to cache.DefaultTTL.
func resolveCacheTTL(args []string) time.Duration {
	if env := os.Getenv("CACHE_TTL"); env != "" {
		if d, err := time.ParseDuration(env); err == nil && d > 0 {
			return d
		}
		slog.Warn("invalid CACHE_TTL value", "value", env)
	}
	for _, arg := range args {
		if v, ok := strings.CutPrefix(arg, "--cache-ttl="); ok {
			if d, err := time.ParseDuration(v); err == nil && d > 0 {
				return d
			}
			slog.Warn("invalid --cache-ttl value", "value", v)
		}
	}
	return cache.DefaultTTL
}

// hasRefresh reports whether --refresh forces fresh release resolution.
func hasRefresh(args []string) bool {
	for _, arg := range args {
		if arg == "--refresh" {
			return true
		}
	}
	return false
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
