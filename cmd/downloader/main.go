package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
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

	application, err := app.New()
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

func setupGracefulShutdown(cancel context.CancelFunc, outputDir string) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigCh
		cancel()
		_ = filesystem.CleanupPartFiles(outputDir)
	}()
}
