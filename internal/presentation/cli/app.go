package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
)

// Run parses CLI flags and executes the requested command.
func Run(ctx context.Context, application *app.Application, args []string) int {
	fs := flag.NewFlagSet("downloader", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	all := fs.Bool("all", false, "download all components")
	componentsFlag := fs.String("component", "", "comma-separated component ids (e.g. rehlds,reapi)")
	targetOSFlag := fs.String("os", "", "target OS: linux, win32 (\"windows\" also accepted); empty = every OS")
	output := fs.String("output", "", "override download directory")
	deleteArchives := fs.Bool("delete-archives", false, "remove downloaded archive files after installing into dist/")
	list := fs.Bool("list", false, "list available components")
	help := fs.Bool("help", false, "show help")
	logLevel := fs.String("log-level", "", "log level (debug, info, warn, error); already applied at startup")
	_ = fs.Bool("h", false, "show help")
	_ = fs.Bool("refresh", false, "force fresh GitHub resolution, ignoring the cache; already applied at startup")
	_ = fs.String("cache-ttl", "", "release cache freshness window (e.g. 1h, 30m); already applied at startup")
	_ = fs.String("rate-limit", "", "throttle downloads to bytes/s (e.g. 500k, 2m); already applied at startup")

	if err := fs.Parse(args); err != nil {
		slog.Error("flag parse failed", "args", args)
		return 2
	}

	if *help || containsHelp(args) {
		printHelp(os.Stdout)
		return 0
	}

	if *list {
		components := application.Catalog.Handle(listcomponents.Query{})
		slog.Info("listing components", "count", len(components))
		printComponents(os.Stdout, components)
		return 0
	}

	targetOS, err := parseTargetOS(*targetOSFlag)
	if err != nil {
		slog.Error("invalid target OS", "error", err)
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 2
	}

	selected, err := resolveComponents(application, *all, *componentsFlag)
	if err != nil {
		slog.Error("resolve components failed", "error", err)
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	slog.Info("components resolved", "count", len(selected), "log_level", *logLevel)

	if *output != "" {
		selected = applyOutputPath(selected, *output)
		slog.Info("output directory overridden", "path", *output)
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
			fmt.Fprintf(os.Stderr, "\r[%s] %s\n", sourceID, status)
			return
		}
		if total <= 0 {
			fmt.Fprintf(os.Stderr, "\r[%s] downloading... %s", sourceID, formatBytes(downloaded))
			return
		}
		pct := float64(downloaded) / float64(total) * 100
		if downloaded < total {
			fmt.Fprintf(os.Stderr, "\r[%s] %5.1f%% (%s / %s)", sourceID, pct, formatBytes(downloaded), formatBytes(total))
			return
		}
		// Completed: clear the progress line (ANSI ESC to clear to end of line)
		fmt.Fprint(os.Stderr, "\r\033[K")
	}

	start := time.Now()
	results, err := application.Download.Handle(ctx, download.Command{
		Components:     selected,
		TargetOS:       targetOS,
		Reporter:       reporter,
		DeleteArchives: *deleteArchives,
	})
	fmt.Fprintln(os.Stderr)
	elapsed := time.Since(start)

	if err != nil {
		slog.Error("download run failed", "error", err)
	}

	for _, r := range results {
		if len(r.Archives) == 0 {
			slog.Error("component download failed", "component", r.Component.ID, "error", r.Err)
			fmt.Printf("%s %s: %v\n", colorize("✗ FAIL", ansiRed), r.Component.Name, r.Err)
			continue
		}
		for _, ar := range r.Archives {
			label := r.Component.Name
			if l := ar.Source.Label(); l != "" {
				label = r.Component.Name + " (" + l + ")"
			}
			if ar.Err != nil {
				slog.Error("source download failed", "component", r.Component.ID, "source", ar.Source.Label(), "error", ar.Err)
				fmt.Printf("%s %s: %v\n", colorize("✗ FAIL", ansiRed), label, ar.Err)
				continue
			}
			slog.Info("component downloaded",
				"component", r.Component.ID,
				"source", ar.Source.Label(),
				"release", ar.Release.TagName,
				"saved_to", ar.SavedPath,
			)
			fmt.Printf("%s %s %s → %s\n", colorize("✓ OK", ansiGreen), label, ar.Release.TagName, ar.SavedPath)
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
	fmt.Printf("Total downloaded: %s in %s\n", formatBytes(totalDownloaded), formatDuration(elapsed))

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

func containsHelp(args []string) bool {
	for _, arg := range args {
		switch arg {
		case "--help", "-help", "-h":
			return true
		}
	}
	return false
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, "ReHLDS Downloader — fetch latest ReHLDS ecosystem releases from GitHub")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  downloader [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintln(w, "  --all                  Download all components")
	fmt.Fprintln(w, "  --component ids        Comma-separated component ids")
	fmt.Fprintln(w, "  --os os                Target OS: linux, win32 (empty = every OS)")
	fmt.Fprintln(w, "  --output path          Override download directory")
	fmt.Fprintln(w, "  --list                 List available components")
	fmt.Fprintln(w, "  --log-level level      Log level: debug, info, warn, error")
	fmt.Fprintln(w, "  --cache-ttl duration   Release cache freshness window (e.g. 1h, 30m)")
	fmt.Fprintln(w, "  --refresh              Force fresh GitHub resolution, ignoring the cache")
	fmt.Fprintln(w, "  --rate-limit rate      Throttle downloads to bytes/s (e.g. 500k, 2m)")
	fmt.Fprintln(w, "  --delete-archives      Remove downloaded archive files after install")
	fmt.Fprintln(w, "  --help                 Show this help")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Environment:")
	fmt.Fprintln(w, "  GITHUB_TOKEN           Optional GitHub API token (higher rate limits)")
	fmt.Fprintln(w, "  CACHE_TTL              Release cache freshness window (default: 1h)")
	fmt.Fprintln(w, "  LOG_LEVEL              Log level: debug, info, warn, error (default: info)")
	fmt.Fprintln(w, "  RATE_LIMIT             Download rate limit in bytes/s (default: unlimited)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "All logs are written to downloader.log (truncated on each run).")
	fmt.Fprintln(w, "Examples:")
	fmt.Fprintln(w, "  downloader --all")
	fmt.Fprintln(w, "  downloader --all --os linux")
	fmt.Fprintln(w, "  downloader --component rehlds,reapi --output ./server")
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

const (
	ansiGreen = "\x1b[32m"
	ansiRed   = "\x1b[31m"
	ansiReset = "\x1b[0m"
)

// colorize wraps text in the given ANSI color so download results are readable
// at a glance: OK in green, FAIL in red.
func colorize(text, color string) string {
	return color + text + ansiReset
}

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
