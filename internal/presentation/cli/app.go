package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
)

// NewRootCommand builds the CLI root command. The runner callback receives the
// fully parsed command and returns a process exit code; it is supplied by the
// composition root so presentation stays free of infrastructure imports.
func NewRootCommand(run func(cmd *cobra.Command, args []string) int) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "go-rehlds-downloader",
		Short:   "ReHLDS Downloader",
		Version: Version,
		Long: `Downloads the latest binary releases of the ReHLDS ecosystem components
(ReHLDS, ReGameDLL, Metamod-R, ReAPI, ReSemiclip, ReUnion, ReChecker,
AMX Mod X) from GitHub into ./rehlds_output/.

All logs go to downloader.log (truncated on each run).

Environment:
  GITHUB_TOKEN   optional GitHub API token (higher rate limits)
  LOG_LEVEL      log level: debug, info (default), warn, error
  CACHE_TTL      release cache freshness window (default: 1h)
  RATE_LIMIT     download rate limit in bytes/s (default: unlimited)`,
		Example: `  go-rehlds-downloader --all
  go-rehlds-downloader --all --os linux
  go-rehlds-downloader --component rehlds,reapi --output ./server
  go-rehlds-downloader --list`,
		// Errors are reported by the callbacks below (or by the CLI run
		// itself); a failed download must not dump the usage text again.
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          noPositionalArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if code := run(c, args); code != 0 {
				return &ExitError{Code: code}
			}
			return nil
		},
	}

	flags := cmd.Flags()
	flags.BoolP("all", "a", false, "download all components")
	flags.StringP("component", "c", "", "comma-separated component ids (e.g. rehlds,reapi)")
	flags.StringP("os", "O", "", `target OS: linux, win32 ("windows" also accepted); empty = every OS`)
	flags.StringP("output", "o", "", "override download directory")
	flags.BoolP("list", "l", false, "list available components")
	flags.Bool("export-components", false, "export embedded components.yaml next to the binary and exit")
	flags.BoolP("preserve-archives", "p", false, "keep downloaded archive files after installing into dist/")
	// The help flag is registered with "-?" as shorthand so cobra does not add
	// its default "-h, --help" (which would look redundant next to "-?").
	flags.BoolP("help", "?", false, "help for go-rehlds-downloader")
	// Startup flags are declared here too so --help stays truthful; the
	// composition root reads their values before wiring logging and the
	// application graph.
	flags.String("log-level", "", "log level (debug, info, warn, error); applied at startup")
	flags.Duration("cache-ttl", 0, "release cache freshness window (e.g. 1h, 30m); applied at startup")
	flags.BoolP("refresh", "r", false, "force fresh GitHub resolution, ignoring the cache; applied at startup")
	flags.String("rate-limit", "", "throttle downloads to bytes/s (e.g. 500k, 2m); applied at startup")

	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		if errors.Is(err, flag.ErrHelp) || errors.Is(err, pflag.ErrHelp) {
			return err
		}
		printCmdError(c, err.Error())
		return err
	})

	cmd.SetHelpFunc(func(c *cobra.Command, _ []string) {
		fmt.Fprint(c.OutOrStdout(), renderHelp(c))
	})

	cmd.AddCommand(
		&cobra.Command{
			Use:   "version",
			Short: "Print the version and exit",
			Args:  cobra.NoArgs,
			Run: func(c *cobra.Command, _ []string) {
				fmt.Fprintf(c.OutOrStdout(), "%s version %s\n", c.Root().Name(), Version)
			},
		},
	)

	return cmd
}

// Version is the build version, injected at build time via ldflags
// (-X github.com/wopox1337/golang-rehlds-downloader/internal/presentation/cli.Version=...).
var Version = "dev"

// ExitError carries a non-zero process exit code produced by the CLI run so
// the composition root can propagate it out of main.
type ExitError struct{ Code int }

func (e *ExitError) Error() string {
	return fmt.Sprintf("cli run failed with exit code %d", e.Code)
}

// noPositionalArgs rejects stray positional arguments (e.g. a typo like
// "downloader all") with a clear message instead of silently ignoring them.
func noPositionalArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	err := fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath())
	printCmdError(cmd, err.Error())
	return err
}

// Run executes the parsed CLI command against the wired application and
// returns a process exit code (0 = success).
func Run(ctx context.Context, application *app.Application, cmd *cobra.Command) int {
	out := cmd.OutOrStdout()
	errOut := cmd.ErrOrStderr()

	all, _ := cmd.Flags().GetBool("all")
	componentsFlag, _ := cmd.Flags().GetString("component")
	targetOSFlag, _ := cmd.Flags().GetString("os")
	output, _ := cmd.Flags().GetString("output")
	list, _ := cmd.Flags().GetBool("list")
	preserveArchives, _ := cmd.Flags().GetBool("preserve-archives")
	logLevel, _ := cmd.Flags().GetString("log-level")

	if list {
		components := application.Catalog.Handle(listcomponents.Query{})
		slog.Info("listing components", "count", len(components))
		printComponents(out, components)
		return 0
	}

	targetOS, err := parseTargetOS(targetOSFlag)
	if err != nil {
		slog.Error("invalid target OS", "error", err)
		fmt.Fprintf(errOut, "error: %v\n", err)
		return 2
	}

	selected, err := resolveComponents(application, all, componentsFlag)
	if err != nil {
		slog.Error("resolve components failed", "error", err)
		fmt.Fprintf(errOut, "error: %v\n", err)
		return 1
	}
	slog.Info("components resolved", "count", len(selected), "log_level", logLevel)

	if output != "" {
		selected = applyOutputPath(selected, output)
		slog.Info("output directory overridden", "path", output)
	}

	ids := make([]string, 0, len(selected))
	for _, c := range selected {
		ids = append(ids, c.ID)
	}
	osLog := string(targetOS)
	if osLog == "" {
		osLog = "all"
	}
	slog.Info("starting download run", "components", strings.Join(ids, ","), "target_os", osLog)

	reporter := func(sourceID string, downloaded, total int64, status string) {
		// Print ephemeral progress on stderr using a carriage return so the
		// line is overwritten. When a download finishes, explicitly clear
		// the line to avoid leftover characters from concurrent progress
		// writers mixing with stdout output.
		if status != "" {
			fmt.Fprintf(errOut, "\r[%s] %s\n", sourceID, status)
			return
		}
		if total <= 0 {
			fmt.Fprintf(errOut, "\r[%s] downloading... %s", sourceID, formatBytes(downloaded))
			return
		}
		pct := float64(downloaded) / float64(total) * 100
		if downloaded < total {
			fmt.Fprintf(errOut, "\r[%s] %5.1f%% (%s / %s)", sourceID, pct, formatBytes(downloaded), formatBytes(total))
			return
		}
		// Completed: clear the progress line (ANSI ESC to clear to end of line)
		fmt.Fprint(errOut, "\r\033[K")
	}

	start := time.Now()
	results, err := application.Download.Handle(ctx, download.Command{
		Components:       selected,
		TargetOS:         targetOS,
		Reporter:         reporter,
		PreserveArchives: preserveArchives,
	})
	fmt.Fprintln(errOut)
	elapsed := time.Since(start)

	if err != nil {
		slog.Error("download run failed", "error", err)
	}

	for _, r := range results {
		if len(r.Archives) == 0 {
			slog.Error("component download failed", "component", r.Component.ID, "error", r.Err)
			fmt.Fprintf(out, "%s %s: %v\n", failLabelStyle.Render("✗ FAIL"), r.Component.Name, r.Err)
			continue
		}
		for _, ar := range r.Archives {
			label := r.Component.Name
			if l := ar.Source.Label(); l != "" {
				label = r.Component.Name + " (" + l + ")"
			}
			if ar.Err != nil {
				slog.Error("source download failed", "component", r.Component.ID, "source", ar.Source.Label(), "error", ar.Err)
				fmt.Fprintf(out, "%s %s: %v\n", failLabelStyle.Render("✗ FAIL"), label, ar.Err)
				continue
			}
			slog.Info("component downloaded",
				"component", r.Component.ID,
				"source", ar.Source.Label(),
				"release", ar.Release.TagName,
				"saved_to", ar.SavedPath,
			)
			fmt.Fprintf(out, "%s %s %s → %s\n", okLabelStyle.Render("✓ OK"), label, ar.Release.TagName, ar.SavedPath)
		}
	}

	var totalDownloaded int64
	for _, r := range results {
		for _, ar := range r.Archives {
			if ar.Err == nil {
				totalDownloaded += ar.Asset.Size
			}
		}
	}
	fmt.Fprintf(out, "Total downloaded: %s in %s\n", formatBytes(totalDownloaded), formatDuration(elapsed))

	if err != nil || anyFailed(results) {
		return 1
	}

	return 0
}

func anyFailed(results []download.Result) bool {
	for _, r := range results {
		if r.Err != nil {
			return true
		}
	}
	return false
}

// parseTargetOS validates the --os flag value. An empty value means "download
// every OS"; "windows" is accepted as an alias for the canonical "win32".
func parseTargetOS(raw string) (entity.OS, error) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	switch raw {
	case "":
		return "", nil
	case "linux":
		return entity.OSLinux, nil
	case "win32", "windows":
		return entity.OSWin32, nil
	default:
		return "", fmt.Errorf("unknown OS %q: use linux or win32 (or leave empty for every OS)", raw)
	}
}

func resolveComponents(application *app.Application, all bool, componentsFlag string) ([]entity.Component, error) {
	catalog := application.Catalog.Handle(listcomponents.Query{})

	if all {
		return catalog, nil
	}

	if componentsFlag != "" {
		ids := strings.Split(componentsFlag, ",")
		selected := make([]entity.Component, 0, len(ids))
		known := make(map[string]entity.Component, len(catalog))
		for _, c := range catalog {
			known[c.ID] = c
		}

		for _, raw := range ids {
			id := strings.TrimSpace(raw)
			if id == "" {
				continue
			}
			comp, ok := known[id]
			if !ok {
				return nil, fmt.Errorf("unknown component %q (use --list to see ids)", id)
			}
			selected = append(selected, comp)
		}

		if len(selected) == 0 {
			return nil, fmt.Errorf("no valid components in --component flag")
		}
		return selected, nil
	}

	return nil, fmt.Errorf("specify --all or --component (use --help for usage)")
}

func applyOutputPath(components []entity.Component, output string) []entity.Component {
	out := make([]entity.Component, len(components))
	for i, c := range components {
		c.DownloadPath = output
		out[i] = c
	}
	return out
}

func printComponents(w io.Writer, components []entity.Component) {
	for _, c := range components {
		source := ""
		if len(c.Sources) > 0 {
			source = c.Sources[0].URL
		}
		fmt.Fprintf(w, "%-12s %-14s %s\n", c.ID, c.Name, source)
	}
}

// formatBytes renders a byte count with a human-friendly binary unit.
func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func formatDuration(d time.Duration) string {
	seconds := d.Seconds()
	if seconds < 1 {
		return fmt.Sprintf("%.2fs", seconds)
	}
	return fmt.Sprintf("%.1fs", seconds)
}
