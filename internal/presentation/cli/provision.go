package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/resolve"
)

// newProvisionCommands builds the non-interactive resolve/plan/install
// subcommands over one shared input model: a selection is either a declarative
// environment manifest or the legacy --component/--all flags. Resolution
// always goes through the existing resolver — no second resolution path.
func newProvisionCommands(d *deps) []*cobra.Command {
	return []*cobra.Command{
		newResolveCommand(d),
		newPlanCommand(d),
		newInstallCommand(d),
	}
}

// addSelectionFlags registers the shared component-selection flags.
func addSelectionFlags(flags *pflag.FlagSet) {
	flags.String("manifest", "", "declarative environment manifest (YAML) describing the desired state")
	flags.StringP("component", "c", "", `comma-separated component ids; "id@version" pins an explicit version`)
	flags.BoolP("all", "a", false, "select all add-on components")
	flags.StringP("os", "O", "", `target OS: linux, win32; empty = every OS (overrides --manifest when set explicitly)`)
	flags.String("engine", "", engineHelp)
	flags.StringP("game", "g", "", `target game id (overrides --manifest when set explicitly)`)
}

// provisionSelection is the resolved input of a provision command: merged
// requirements plus the target they apply to.
type provisionSelection struct {
	requirements []entity.VersionRequirement
	targetOS     entity.OS
	targetGame   entity.Game
	modularBase  bool
}

// buildProvisionSelection derives the command's selection from either
// --manifest (via the manifest loader + desire query) or the legacy
// --component/--all flags. Explicit --os/--game flags override the manifest's
// values. The derivation performs no network calls.
func buildProvisionSelection(ctx context.Context, application *app.Application, cmd *cobra.Command) (provisionSelection, error) {
	manifestPath, _ := cmd.Flags().GetString("manifest")
	componentsFlag, _ := cmd.Flags().GetString("component")
	all, _ := cmd.Flags().GetBool("all")
	engine, _ := cmd.Flags().GetString("engine")

	var sel provisionSelection
	if engine != "" && all {
		return sel, usagef("--engine and --all are mutually exclusive; select add-ons explicitly with --component")
	}

	switch {
	case manifestPath != "":
		if componentsFlag != "" || all {
			return sel, usagef("--manifest and --component/--all are mutually exclusive")
		}
		m, err := application.Manifests.LoadManifest(manifestPath)
		if err != nil {
			if errors.Is(err, entity.ErrInvalidManifest) {
				return sel, err
			}
			// Unreadable file / transport problem: an input problem.
			return sel, usagef("load manifest: %v", err)
		}
		desire, err := application.Desire.Handle(ctx, m)
		if err != nil {
			return sel, err
		}
		sel.requirements = desire.Requirements
		sel.targetOS = desire.TargetOS
		sel.targetGame = desire.TargetGame
	case componentsFlag != "" || all || engine != "":
		var reqs []componentRequirement
		if componentsFlag != "" {
			// Explicit ids win over --all, mirroring the root flow.
			parsed, err := parseComponentRequirements(componentsFlag)
			if err != nil {
				return sel, usagef("%v", err)
			}
			reqs = parsed
		} else if all {
			for _, c := range application.Catalog.Handle(listcomponents.Query{}) {
				if !c.IsServerBase() {
					reqs = append(reqs, componentRequirement{id: c.ID})
				}
			}
		}
		if len(reqs) == 0 && engine == "" {
			return sel, usagef("no components selected")
		}
		sel.requirements = make([]entity.VersionRequirement, 0, len(reqs))
		for _, r := range reqs {
			sel.requirements = append(sel.requirements, entity.VersionRequirement{ID: r.id, Version: r.version})
		}
		targetOSFlag, _ := cmd.Flags().GetString("os")
		targetOS, err := parseTargetOS(targetOSFlag)
		if err != nil {
			return sel, usagef("%v", err)
		}
		targetGameFlag, _ := cmd.Flags().GetString("game")
		targetGame, err := parseTargetGame(targetGameFlag, application.Catalog.Games())
		if err != nil {
			return sel, usagef("%v", err)
		}
		sel.targetOS = targetOS
		sel.targetGame = targetGame
	default:
		return sel, usagef("nothing selected; use --manifest <path> or --component <ids>")
	}

	// Explicit CLI flags override the manifest-derived target.
	osFlag, _ := cmd.Flags().GetString("os")
	if cmd.Flags().Changed("os") {
		targetOS, err := parseTargetOS(osFlag)
		if err != nil {
			return sel, usagef("%v", err)
		}
		sel.targetOS = targetOS
	}
	gameFlag, _ := cmd.Flags().GetString("game")
	if cmd.Flags().Changed("game") {
		game, err := parseTargetGame(gameFlag, application.Catalog.Games())
		if err != nil {
			return sel, usagef("%v", err)
		}
		sel.targetGame = game
	}
	if engine != "" {
		reqs, err := withEngine(ctx, application, engine, target(sel.targetOS, sel.targetGame), sel.requirements)
		if err != nil {
			return sel, err
		}
		sel.requirements = reqs
		sel.modularBase = true
	}
	return sel, nil
}

// errUsage marks selection problems caused by invalid command input: bad flag
// values, mutually exclusive flags or an empty selection. They map to exit
// code 2 (invalid input/configuration), distinct from resolution failures (3).
var errUsage = errors.New("invalid selection")

// usagef builds an errUsage-wrapped error.
func usagef(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errUsage, fmt.Sprintf(format, args...))
}

// provisionErrorCode maps selection/build failures onto the automation
// exit-code taxonomy (#40): 2 invalid input/configuration, 3
// resolution/compatibility failure, 1 anything else.
func provisionErrorCode(err error) int {
	switch {
	case errors.Is(err, errUsage),
		errors.Is(err, entity.ErrInvalidManifest),
		errors.Is(err, entity.ErrUnknownGame): // unknown target ids are input errors
		return 2
	case errors.Is(err, entity.ErrUnknownComponent),
		errors.Is(err, entity.ErrVersionNotFound),
		errors.Is(err, entity.ErrVersionYanked),
		errors.Is(err, entity.ErrUnsatisfiable),
		errors.Is(err, entity.ErrDependencyCycle),
		errors.Is(err, entity.ErrIncompatibleTarget),
		errors.Is(err, entity.ErrUnknownProfile):
		return 3
	default:
		return 1
	}
}

// newProvisionApp wires the application for a provision subcommand run,
// translating wiring failures into the generic exit code.
func newProvisionApp(d *deps, cmd *cobra.Command) (*app.Application, int, error) {
	application, err := d.application(cmd)
	if err != nil {
		return nil, 1, fmt.Errorf("failed to initialize: %w", err)
	}
	return application, 0, nil
}

// --- resolve ---------------------------------------------------------------

type resolveJSONResult struct {
	Target     targetJSON          `json:"target"`
	Components []resolvedEntryJSON `json:"components"`
}

type targetJSON struct {
	Game string `json:"game,omitempty"`
	OS   string `json:"os,omitempty"`
}

type resolvedEntryJSON struct {
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
	Pinned  bool   `json:"pinned"`
}

func newResolveCommand(d *deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "resolve",
		Short: "Resolve versions and dependencies without downloading",
		Long: `Resolve the selected components to concrete versions in install order.

Pure planning work: no downloads, no filesystem writes. Fails with exit code 3
on unknown components, unsatisfiable constraints or incompatible targets.`,
		Example: `  go-rehlds-downloader resolve --manifest server.yaml
  go-rehlds-downloader resolve --component rehlds,reapi@3.8.1.0 --json`,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()

			application, wireCode, err := newProvisionApp(d, cmd)
			if err != nil {
				fmt.Fprintln(errOut, err)
				return &ExitError{Code: wireCode}
			}

			sel, err := buildProvisionSelection(cmd.Context(), application, cmd)
			if err != nil {
				fmt.Fprintf(errOut, "error: %v\n", err)
				return &ExitError{Code: provisionErrorCode(err)}
			}

			resolution, err := application.Resolve.Handle(cmd.Context(), resolve.Query{
				Requirements: sel.requirements,
				Target:       target(sel.targetOS, sel.targetGame),
			})
			if err != nil {
				slogError(cmd, "resolution failed", err)
				fmt.Fprintf(errOut, "error: %v\n", err)
				return &ExitError{Code: provisionErrorCode(err)}
			}
			asJSON, _ := cmd.Flags().GetBool("json")
			if asJSON {
				writeJSON(out, resolveToJSON(sel, resolution))
				return nil
			}
			printResolution(out, sel, resolution)
			return nil
		},
	}
	addSelectionFlags(cmd.Flags())
	addStartupFlags(cmd.Flags())
	cmd.Flags().Bool("json", false, "print a machine-readable JSON result")
	return cmd
}

func resolveToJSON(sel provisionSelection, resolution entity.Resolution) resolveJSONResult {
	out := resolveJSONResult{
		Target:     targetJSON{Game: sel.targetGame.ID, OS: string(sel.targetOS)},
		Components: make([]resolvedEntryJSON, 0, len(resolution.Order)),
	}
	for _, id := range resolution.Order {
		c := resolution.Components[id]
		out.Components = append(out.Components, resolvedEntryJSON{ID: id, Version: c.Version, Pinned: c.Pinned})
	}
	return out
}

func printResolution(w io.Writer, sel provisionSelection, resolution entity.Resolution) {
	fmt.Fprintf(w, "Resolved %d %s · %s\n\n", len(resolution.Order), plural("component", len(resolution.Order)), displayDownloadTarget(target(sel.targetOS, sel.targetGame)))
	for _, id := range resolution.Order {
		c := resolution.Components[id]
		version := c.Version
		if version == "" {
			version = "(latest)"
		}
		line := fmt.Sprintf("  %-28s %s", id, version)
		if c.Pinned {
			line += "  [pinned]"
		}
		fmt.Fprintln(w, line)
	}
}

// --- plan ------------------------------------------------------------------

type planJSONResult struct {
	Target     targetJSON          `json:"target"`
	Components []componentPlanJSON `json:"components"`
}

type componentPlanJSON struct {
	ID        string         `json:"id"`
	Name      string         `json:"name,omitempty"`
	Version   string         `json:"version,omitempty"`
	Artifacts []artifactJSON `json:"artifacts,omitempty"`
	Failures  []string       `json:"failures,omitempty"`
	Error     string         `json:"error,omitempty"`
}

type artifactJSON struct {
	Source    string `json:"source"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	URL       string `json:"url"`
	Version   string `json:"version"`
	LocalOnly bool   `json:"local_cache_only,omitempty"`
}

func newPlanCommand(d *deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Preview what an install would download and do",
		Long: `Resolve releases and select artifacts without touching the filesystem.

The plan makes network calls (release lookups, cached per --cache-ttl) but
never writes files, so it is safe for CI previews before a real install.`,
		Example: `  go-rehlds-downloader plan --manifest server.yaml
  go-rehlds-downloader plan --all --os linux --json`,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()

			application, wireCode, err := newProvisionApp(d, cmd)
			if err != nil {
				fmt.Fprintln(errOut, err)
				return &ExitError{Code: wireCode}
			}

			sel, err := buildProvisionSelection(cmd.Context(), application, cmd)
			if err != nil {
				fmt.Fprintf(errOut, "error: %v\n", err)
				return &ExitError{Code: provisionErrorCode(err)}
			}

			plan, err := application.Plan.Handle(cmd.Context(), getplan.Query{
				Requirements: sel.requirements,
				TargetOS:     sel.targetOS,
				TargetGame:   sel.targetGame,
				ModularBase:  sel.modularBase,
			})
			if err != nil {
				slogError(cmd, "planning failed", err)
				fmt.Fprintf(errOut, "error: %v\n", err)
				return &ExitError{Code: provisionErrorCode(err)}
			}
			failed := planHasFailures(plan)

			asJSON, _ := cmd.Flags().GetBool("json")
			if asJSON {
				writeJSON(out, planToJSON(sel, plan))
			} else {
				printPlan(out, sel, plan)
			}
			if failed {
				return &ExitError{Code: 3}
			}
			return nil
		},
	}
	addSelectionFlags(cmd.Flags())
	addStartupFlags(cmd.Flags())
	cmd.Flags().Bool("json", false, "print a machine-readable JSON result")
	return cmd
}

func planHasFailures(plan entity.DownloadPlan) bool {
	for _, cp := range plan.Components {
		if cp.Err != nil || len(cp.Failures) > 0 {
			return true
		}
	}
	return false
}

func planToJSON(sel provisionSelection, plan entity.DownloadPlan) planJSONResult {
	out := planJSONResult{
		Target:     targetJSON{Game: sel.targetGame.ID, OS: string(sel.targetOS)},
		Components: make([]componentPlanJSON, 0, len(plan.Components)),
	}
	for _, cp := range plan.Components {
		entry := componentPlanJSON{ID: cp.Component.ID, Name: cp.Component.Name, Version: cp.Version}
		for _, ar := range cp.Artifacts {
			entry.Artifacts = append(entry.Artifacts, artifactJSON{
				Source:    ar.SourceID(cp.Component.ID),
				Name:      ar.Name,
				Size:      ar.Size,
				URL:       ar.URL,
				Version:   ar.Version,
				LocalOnly: ar.LocalOnly,
			})
		}
		for _, f := range cp.Failures {
			entry.Failures = append(entry.Failures, f.Source.Label()+": "+f.Err.Error())
		}
		if cp.Err != nil {
			entry.Error = cp.Err.Error()
		}
		out.Components = append(out.Components, entry)
	}
	return out
}

func printPlan(w io.Writer, sel provisionSelection, plan entity.DownloadPlan) {
	totalSize := int64(0)
	totalArtifacts := 0
	fmt.Fprintf(w, "Plan · %d %s · %s\n\n", len(plan.Components), plural("component", len(plan.Components)), displayDownloadTarget(target(sel.targetOS, sel.targetGame)))
	for _, cp := range plan.Components {
		version := cp.Version
		if version == "" {
			version = "(latest)"
		}
		fmt.Fprintf(w, "  %s (%s)\n", cp.Component.ID, version)
		if cp.Component.Name != "" && cp.Component.Name != cp.Component.ID {
			fmt.Fprintf(w, "    name: %s\n", cp.Component.Name)
		}
		for _, ar := range cp.Artifacts {
			totalSize += ar.Size
			totalArtifacts++
			suffix := ""
			if ar.LocalOnly {
				suffix = " (verified local cache only)"
			}
			fmt.Fprintf(w, "    ↓ %s [%s] %s%s\n", ar.Name, formatBytes(ar.Size), ar.SourceID(cp.Component.ID), suffix)
		}
		for _, f := range cp.Failures {
			fmt.Fprintf(w, "    ! %s: %v\n", f.Source.Label(), f.Err)
		}
		if cp.Err != nil {
			fmt.Fprintf(w, "    ! %v\n", cp.Err)
		}
	}
	fmt.Fprintf(w, "\n%d %s · %s total\n", totalArtifacts, plural("archive", totalArtifacts), formatBytes(totalSize))
}

// --- install ---------------------------------------------------------------

func newInstallCommand(d *deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Download and install the resolved desired state",
		Long: `Materialize the resolved desired state: download every artifact of the
selection and apply each component's install steps serially in resolution order
(dependencies first).`,
		Example: `  go-rehlds-downloader install --manifest server.yaml
  go-rehlds-downloader install --component rehlds,reapi --output ./server`,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()
			ctx := cmd.Context()

			application, wireCode, err := newProvisionApp(d, cmd)
			if err != nil {
				fmt.Fprintln(errOut, err)
				return &ExitError{Code: wireCode}
			}

			sel, err := buildProvisionSelection(ctx, application, cmd)
			if err != nil {
				fmt.Fprintf(errOut, "error: %v\n", err)
				return &ExitError{Code: provisionErrorCode(err)}
			}

			selected := make([]entity.Component, 0, len(sel.requirements))
			for _, req := range sel.requirements {
				component, ok := application.Catalog.FindByID(req.ID)
				if !ok {
					component = entity.Component{ID: req.ID}
				}
				selected = append(selected, component)
			}

			outputDir := application.DefaultOutPath()
			if output, _ := cmd.Flags().GetString("output"); output != "" {
				outputDir = output
			}
			preserveArchives, _ := cmd.Flags().GetBool("preserve-archives")

			start := time.Now()
			request := download.Command{
				TargetOS:         sel.targetOS,
				TargetGame:       sel.targetGame,
				ModularBase:      sel.modularBase,
				PreserveArchives: preserveArchives,
				OutputDir:        outputDir,
				Requirements:     sel.requirements,
			}
			var results []download.Result
			if request.ModularBase {
				results, err = installEngine(ctx, application, request, errOut)
			} else {
				progress := newProgressRenderer(errOut, selected, sel.targetOS)
				fmt.Fprintf(errOut, "%s %d %s · %s\n", downloadTitleStyle.Render("Preparing"), progress.total, plural("archive", progress.total), displayDownloadTarget(target(sel.targetOS, sel.targetGame)))
				request.Reporter = progress.Report
				results, err = application.Download.Handle(ctx, request)
				progress.Finish()
			}
			elapsed := time.Since(start)

			if err != nil {
				slogError(cmd, "install failed", err)
				fmt.Fprintf(errOut, "error: %v\n", err)
				// A failed resolution inside the download command is a typed
				// resolution failure (exit 3); everything else stays generic.
				return &ExitError{Code: provisionErrorCode(err)}
			}
			printDownloadSummary(out, results, elapsed, outputDir)

			if anyFailed(results) {
				return &ExitError{Code: 1}
			}
			return nil
		},
	}
	addSelectionFlags(cmd.Flags())
	addStartupFlags(cmd.Flags())
	flags := cmd.Flags()
	flags.StringP("output", "o", "", "override install directory (default ./rehlds_output)")
	flags.BoolP("preserve-archives", "p", false, "keep downloaded archive files after installing into dist/")
	return cmd
}

// slogError reports a failure to the process log with the command context.
func slogError(_ *cobra.Command, msg string, err error) {
	slog.Error(msg, "error", err)
}
