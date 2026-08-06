package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/filesystem"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/cli"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui"
)

func main() {
	os.Exit(run())
}

func run() int {
	application, err := app.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize: %v\n", err)
		return 1
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	setupGracefulShutdown(cancel, application.DefaultOutPath)

	// CLI mode: any arguments or flags → non-interactive execution.
	if len(os.Args) > 1 {
		return cli.Run(ctx, application, os.Args[1:])
	}

	// TUI mode: no arguments → interactive interface.
	if err := tui.Run(ctx, application); err != nil {
		fmt.Fprintf(os.Stderr, "tui error: %v\n", err)
		return 1
	}

	return 0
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
