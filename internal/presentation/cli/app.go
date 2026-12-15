package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/resolve"
)

// NewRootCommand builds the CLI root command. The runner callback receives the
// fully parsed command and returns a process exit code; it is supplied by the
// composition root so presentation stays free of infrastructure imports.
// manifests optionally wires the manifest loader used by the manifest
// subcommands; without it they are not registered.
// deps carries the optional collaborators injected by the composition root.
// Everything is lazy where it must be: the application graph is built only
// when a command that needs it actually runs.
type deps struct {
	manifests port.ManifestLoader
	// application builds the wired application graph on demand, reading any
	// needed flag values off the executing command. Subcommands registered
	// only when this provider is present.
	application func(cmd *cobra.Command) (*app.Application, error)
}

// RootOption customizes the root command wiring.
type RootOption func(*deps)

// WithManifests injects the manifest loader used by the manifest subcommands.
func WithManifests(l port.ManifestLoader) RootOption {
	return func(d *deps) { d.manifests = l }
}

// WithApplication injects the lazy application factory used by commands that
// need the full graph (catalog, resolver, downloader).
func WithApplication(f func(cmd *cobra.Command) (*app.Application, error)) RootOption {
	return func(d *deps) { d.application = f }
}

func NewRootCommand(run func(cmd *cobra.Command, args []string) int, opts ...RootOption) *cobra.Command {
	d := &deps{}
	for _, opt := range opts {
		opt(d)
	}
	cmd := &cobra.Command{
		Use:     "go-rehlds-downloader",
		Short:   "ReHLDS Downloader",
		Version: Version,
		Long: `Downloads the latest binary releases of the ReHLDS ecosystem components
(ReHLDS, ReGameDLL, Metamod-R, ReAPI, ReSemiclip, ReUnion, ReChecker,
AMX Mod X) from GitHub into ./rehlds_output/.

All logs go to <binary-name>.log next to the binary (truncated on each run).

Environment:
  GITHUB_TOKEN   optional GitHub API token (higher rate limits)
  LOG_LEVEL      log level: debug, info (default), warn, error
  CACHE_TTL      release cache freshness window (default: 1h)
  RATE_LIMIT     download rate limit in bytes/s (default: unlimited)
  REHLDS_TRACE_FILE  optional local Perfetto JSON trace path`,
		Example: `  go-rehlds-downloader --all
  go-rehlds-downloader --all --os linux
  go-rehlds-downloader --all --game cstrike --os linux
  go-rehlds-downloader --engine rehlds --game cstrike --os linux --output ./server
  go-rehlds-downloader --component rehlds,reapi --output ./server
  go-rehlds-downloader --component rehlds@3.8.1.0,reapi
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
	flags.BoolP("all", "a", false, "download all add-on components")
	flags.StringP("component", "c", "", `comma-separated component ids; "id@version" pins an explicit version (e.g. rehlds,reapi@3.8.1.0)`)
	flags.StringP("os", "O", "", `target OS: linux, win32 ("windows" also accepted); empty = every OS`)
	flags.String("engine", "", engineHelp)
	flags.StringP("game", "g", "", "target game (e.g. cstrike, valve); restricts components to those compatible with the game")
	flags.StringP("output", "o", "", "override download directory")
	flags.BoolP("list", "l", false, "list available components")
	flags.Bool("export-components", false, "export embedded components.yaml next to the binary and exit")
	flags.BoolP("preserve-archives", "p", false, "keep downloaded archive files after installing into dist/")
	// The help flag is registered with "-?" as shorthand so cobra does not add
	// its default "-h, --help" (which would look redundant next to "-?").
	flags.BoolP("help", "?", false, "help for go-rehlds-downloader")
	// Startup flags are declared here too so --help stays truthful; the
	// composition root reads their values before wiring logging and the
	// application graph. The same set is repeated on the provision
	// subcommands so they can wire their own application graph.
	addStartupFlags(flags)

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
	cmd.SetVersionTemplate(renderVersion(cmd.Name(), Version))

	var manifestCmd *cobra.Command
	if d.manifests != nil {
		manifestCmd = newManifestCommand(d.manifests)
	}

	cmd.AddCommand(
		&cobra.Command{
			Use:   "version",
			Short: "Print the version and exit",
			Args:  cobra.NoArgs,
			Run: func(c *cobra.Command, _ []string) {
				fmt.Fprint(c.OutOrStdout(), renderVersion(c.Root().Name(), Version))
			},
		},
	)
	if manifestCmd != nil {
		cmd.AddCommand(manifestCmd)
	}
	if d.application != nil {
		cmd.AddCommand(newProvisionCommands(d)...)
	}

	return cmd
}

// addStartupFlags registers the flags the composition root consumes while
// wiring logging and the application graph. They are repeated on every
// command that wires its own application (root + provision subcommands) so
// each --help stays truthful.
func addStartupFlags(flags *pflag.FlagSet) {
	flags.String("log-level", "", "log level (debug, info, warn, error); applied at startup")
	flags.Duration("cache-ttl", 0, "release cache freshness window (e.g. 1h, 30m); applied at startup")
	flags.BoolP("refresh", "r", false, "force fresh GitHub resolution, ignoring the cache; applied at startup")
	flags.String("rate-limit", "", "throttle downloads to bytes/s (e.g. 500k, 2m); applied at startup")
	flags.StringArray("catalog", nil, "additional component catalog: local YAML path or https URL (repeatable); its components get catalog-qualified ids (catalog:component)")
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
	targetGameFlag, _ := cmd.Flags().GetString("game")
	output, _ := cmd.Flags().GetString("output")
	list, _ := cmd.Flags().GetBool("list")
	preserveArchives, _ := cmd.Flags().GetBool("preserve-archives")
	logLevel, _ := cmd.Flags().GetString("log-level")

	targetOS, err := parseTargetOS(targetOSFlag)
	if err != nil {
		slog.Error("invalid target OS", "error", err)
		fmt.Fprintf(errOut, "error: %v\n", err)
		return 2
	}
	targetGame, err := parseTargetGame(targetGameFlag, application.Catalog.Games())
	if err != nil {
		slog.Error("invalid target game", "error", err)
		fmt.Fprintf(errOut, "error: %v\n", err)
		return 2
	}

	if list {
		components := application.Catalog.Handle(listcomponents.Query{TargetGame: targetGame.ID, TargetOS: targetOS})
		slog.Info("listing components", "count", len(components), "target", target(targetOS, targetGame).Describe())
		printComponents(out, cmd.Root().Name(), components)
		return 0
	}

	engine, _ := cmd.Flags().GetString("engine")
	var sel selection
	if engine == "" {
		sel, err = resolveComponents(application, all, componentsFlag, targetGame)
	} else if all {
		err = usagef("--engine and --all are mutually exclusive; select add-ons explicitly with --component")
	} else {
		var addons []entity.VersionRequirement
		if componentsFlag != "" {
			var parsed []componentRequirement
			parsed, err = parseComponentRequirements(componentsFlag)
			for _, r := range parsed {
				addons = append(addons, entity.VersionRequirement{ID: r.id, Version: r.version})
			}
		}
		if err == nil {
			sel.requirements, err = withEngine(ctx, application, engine, target(targetOS, targetGame), addons)
		}
	}
	if err != nil {
		slog.Error("resolve components failed", "error", err)
		fmt.Fprintf(errOut, "error: %v\n", err)
		return 1
	}

	var (
		selected     []entity.Component
		requirements []entity.VersionRequirement
	)
	if len(sel.requirements) > 0 {
		// Explicit version selection: resolve through the shared resolver so
		// pins, constraints and compatibility fail before any download, then
		// hand the requirements to the download command (which follows the
		// deterministic resolution order, dependencies first).
		selected, err = resolvePinnedSelection(ctx, application, sel.requirements, targetOS, targetGame)
		if err != nil {
			slog.Error("version resolution failed", "error", err)
			fmt.Fprintf(errOut, "error: %v\n", err)
			return 1
		}
		requirements = sel.requirements
		slog.Info("version selection resolved", "components", len(selected), "log_level", logLevel)
	} else {
		selected = sel.components
		slog.Info("components resolved", "count", len(selected), "log_level", logLevel)
	}

	outputDir := application.DefaultOutPath()
	if output != "" {
		outputDir = output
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
	slog.Info("starting download run", "components", strings.Join(ids, ","), "target_os", osLog, "target_game", targetGame.ID)

	start := time.Now()
	command := download.Command{
		TargetOS:         targetOS,
		TargetGame:       targetGame,
		PreserveArchives: preserveArchives,
		ModularBase:      engine != "",
		OutputDir:        outputDir,
	}
	if len(requirements) > 0 {
		command.Requirements = requirements
	} else {
		command.Components = selected
	}
	var results []download.Result
	if command.ModularBase {
		results, err = installEngine(ctx, application, command, errOut)
	} else {
		progress := newProgressRenderer(errOut, selected, targetOS)
		fmt.Fprintf(errOut, "%s %d %s · %s\n", downloadTitleStyle.Render("Preparing"), progress.total, plural("archive", progress.total), displayDownloadTarget(target(targetOS, targetGame)))
		command.Reporter = progress.Report
		results, err = application.Download.Handle(ctx, command)
		progress.Finish()
	}
	elapsed := time.Since(start)

	if err != nil {
		slog.Error("download run failed", "error", err)
		fmt.Fprintf(errOut, "error: %v\n", err)
		if len(results) == 0 {
			return 1
		}
	}

	for _, r := range results {
		for _, ar := range r.Archives {
			if ar.Err == nil {
				slog.Info("component installed", "component", r.Component.ID, "source", ar.Source.Label(), "release", ar.Artifact.Version, "saved_to", ar.SavedPath)
			}
		}
	}
	printDownloadSummary(out, results, elapsed, outputDir)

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

// parseTargetGame validates the --game flag value against the catalog's game
// registry. An empty value means "any game". Unknown ids fail so typos are
// caught before a run instead of silently installing for nothing.
func parseTargetGame(raw string, games []entity.Game) (entity.Game, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return entity.Game{}, nil
	}
	for _, g := range games {
		if g.ID == raw {
			return g, nil
		}
	}
	return entity.Game{}, fmt.Errorf("unknown game %q (use --list --game to see the ids, or leave empty for any game)", raw)
}

// target builds the run target for compatibility filtering and display.
func target(targetOS entity.OS, targetGame entity.Game) entity.Target {
	return entity.Target{Game: targetGame, Platform: targetOS}
}

// selection is the outcome of parsing the run flags: either a legacy component
// list (latest releases, no version metadata) or an explicit requirement set
// routed through the shared resolver. Exactly one of the two is populated.
type selection struct {
	components   []entity.Component
	requirements []entity.VersionRequirement
}

// resolveComponents translates the --all/--component flags into a selection.
// An unpinned selection keeps the legacy latest-only behavior; as soon as one
// component pins an explicit version the whole selection is routed through the
// shared resolver (see resolvePinnedSelection) so pins are validated and never
// silently overridden.
func resolveComponents(application *app.Application, all bool, componentsFlag string, targetGame entity.Game) (selection, error) {
	if all {
		var components []entity.Component
		for _, c := range application.Catalog.Handle(listcomponents.Query{TargetGame: targetGame.ID}) {
			if !c.IsServerBase() {
				components = append(components, c)
			}
		}
		return selection{components: components}, nil
	}

	if componentsFlag == "" {
		return selection{}, fmt.Errorf("specify --all or --component (use --help for usage)")
	}

	requirements, err := parseComponentRequirements(componentsFlag)
	if err != nil {
		return selection{}, err
	}

	full := application.Catalog.Handle(listcomponents.Query{})
	known := make(map[string]entity.Component, len(full))
	for _, c := range full {
		known[c.ID] = c
	}

	if !hasExplicitVersion(requirements) {
		selected := make([]entity.Component, 0, len(requirements))
		for _, req := range requirements {
			comp, ok := known[req.id]
			if !ok {
				return selection{}, fmt.Errorf("unknown component %q (use --list to see ids)", req.id)
			}
			if targetGame.ID != "" && !comp.CompatibleWithGame(targetGame.ID) {
				return selection{}, fmt.Errorf("%w: component %q does not support game %q", entity.ErrIncompatibleTarget, req.id, targetGame.ID)
			}
			selected = append(selected, comp)
		}

		if len(selected) == 0 {
			return selection{}, fmt.Errorf("no valid components in --component flag")
		}
		return selection{components: selected}, nil
	}

	out := make([]entity.VersionRequirement, 0, len(requirements))
	for _, req := range requirements {
		if _, ok := known[req.id]; !ok {
			return selection{}, fmt.Errorf("unknown component %q (use --list to see ids)", req.id)
		}
		out = append(out, entity.VersionRequirement{ID: req.id, Version: req.version})
	}
	return selection{requirements: out}, nil
}

// resolvePinnedSelection resolves an explicit version selection through the
// shared resolver (the same handler pkg/appservice wraps) and maps the
// deterministic resolution order back to catalog components. Resolution
// failures — unknown component, incompatible target, unknown or yanked version,
// unsatisfiable constraints, dependency cycles — abort the run before any
// download, and the resolver never overrides an explicit pin.
func resolvePinnedSelection(ctx context.Context, application *app.Application, requirements []entity.VersionRequirement, targetOS entity.OS, targetGame entity.Game) ([]entity.Component, error) {
	resolution, err := application.Resolve.Handle(ctx, resolve.Query{
		Requirements: requirements,
		Target:       entity.Target{Game: targetGame, Platform: targetOS},
	})
	if err != nil {
		return nil, err
	}
	selected := orderComponents(application, resolution.Order)
	if len(selected) == 0 {
		return nil, fmt.Errorf("resolution produced no installable components")
	}
	return selected, nil
}

// orderComponents maps a resolution order (component ids) back to catalog
// components, preserving the order, so a resolved run renders progress over the
// same component set the download plan installs.
func orderComponents(application *app.Application, order []string) []entity.Component {
	full := application.Catalog.Handle(listcomponents.Query{})
	byID := make(map[string]entity.Component, len(full))
	for _, c := range full {
		byID[c.ID] = c
	}
	out := make([]entity.Component, 0, len(order))
	for _, id := range order {
		if c, ok := byID[id]; ok {
			out = append(out, c)
		}
	}
	return out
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
