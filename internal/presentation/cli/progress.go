package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
)

var (
	downloadTitleStyle   = lipgloss.NewStyle().Bold(true).Foreground(helpAccent)
	downloadActiveStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color(helpFlagColor))
	downloadSuccessStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(helpOkColor))
	downloadErrorStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(helpErrColor))
	downloadMetaStyle    = lipgloss.NewStyle().Foreground(helpMuted)
	packageNameStyle     = lipgloss.NewStyle().Bold(true)
)

// progressRenderer turns the many low-level download, install and patch events
// into one live status line. Install and patch events remain available to other
// reporters (and in the binary-named log file), but do not flood the CLI.
type progressRenderer struct {
	w io.Writer

	sources   map[string]progressSource
	completed map[string]bool
	terminal  map[string]int
	total     int
	rendered  bool
	lastDraw  time.Time
	mu        sync.Mutex
}

type progressSource struct {
	label          string
	terminalEvents int
}

func newProgressRenderer(w io.Writer, components []entity.Component, targetOS entity.OS) *progressRenderer {
	p := &progressRenderer{
		w:         w,
		sources:   make(map[string]progressSource),
		completed: make(map[string]bool),
		terminal:  make(map[string]int),
	}
	for _, component := range components {
		for _, source := range component.ActiveSources(targetOS) {
			key := entity.SourceKeyFor(component.ID, source)
			label := component.Name
			if sourceLabel := source.Label(); sourceLabel != "" {
				label += " (" + sourceLabel + ")"
			}
			terminalEvents := 1
			if source.OS == "" && targetOS == "" && len(component.SupportedOS) > 0 {
				terminalEvents = len(component.SupportedOS)
			}
			p.sources[key] = progressSource{label: label, terminalEvents: terminalEvents}
			p.total++
		}
	}
	return p
}

func (p *progressRenderer) Report(sourceID string, downloaded, total int64, status string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// Each parallel transfer reports independently. Limit only byte-progress
	// redraws globally so they do not make the shared live line flicker.
	if status == "" && time.Since(p.lastDraw) < 100*time.Millisecond {
		return
	}

	source, ok := p.sources[sourceID]
	if !ok {
		source = progressSource{label: sourceID}
	}

	if p.isComplete(sourceID, source, status) {
		p.completed[sourceID] = true
	}

	message := p.message(source.label, downloaded, total, status)
	if len(p.completed) == p.total && p.total > 0 {
		message = fmt.Sprintf("Installed %d %s", p.total, plural("archive", p.total))
	}
	p.render(message)
}

func (p *progressRenderer) isComplete(sourceID string, source progressSource, status string) bool {
	if p.completed[sourceID] {
		return false
	}
	if status != "Installed" {
		return false
	}
	p.terminal[sourceID]++
	return p.terminal[sourceID] >= source.terminalEvents
}

func (p *progressRenderer) message(label string, downloaded, total int64, status string) string {
	switch status {
	case "", "Skipped (cached)":
		prefix := "Downloading"
		if status != "" {
			prefix = "Using cached archive for"
		}
		if total > 0 {
			return fmt.Sprintf("%s %s  %s / %s", prefix, label, formatBytes(downloaded), formatBytes(total))
		}
		return fmt.Sprintf("%s %s  %s", prefix, label, formatBytes(downloaded))
	case "Downloaded", "Installing...", "Installed":
		return "Installing " + label
	case "Install failed":
		return status + ": " + label
	default:
		return status + ": " + label
	}
}

func (p *progressRenderer) render(message string) {
	// ESC[K removes remnants of a longer preceding line. A single locked writer
	// prevents concurrent downloads from interleaving their progress output.
	fmt.Fprintf(p.w, "\r\033[K%s %s", downloadActiveStyle.Render("›"), message)
	p.rendered = true
	p.lastDraw = time.Now()
}

func (p *progressRenderer) Finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.rendered {
		fmt.Fprint(p.w, "\r\033[K")
	}
}

func printDownloadSummary(w io.Writer, results []download.Result, elapsed time.Duration, outputPath string) {
	var totalDownloaded int64
	var installed, failed int

	fmt.Fprintln(w, downloadTitleStyle.Render("Download complete"))
	for _, result := range results {
		if len(result.Archives) == 0 {
			failed++
			fmt.Fprintf(w, "  %s %s — %v\n", downloadErrorStyle.Render("[FAIL]"), packageNameStyle.Render(result.Component.Name), result.Err)
			continue
		}
		for _, archive := range result.Archives {
			label := result.Component.Name
			if sourceLabel := archive.Source.Label(); sourceLabel != "" {
				label += " (" + sourceLabel + ")"
			}
			if archive.Err != nil {
				failed++
				fmt.Fprintf(w, "  %s %s — %v\n", downloadErrorStyle.Render("[FAIL]"), packageNameStyle.Render(label), archive.Err)
				continue
			}
			installed++
			totalDownloaded += archive.Artifact.Size
			version := archive.Artifact.Version
			if archive.Reused {
				version += " (verified local cache)"
			}
			fmt.Fprintf(w, "  %s %-34s %s\n", downloadSuccessStyle.Render("[OK]"), label, version)
		}
	}

	summary := fmt.Sprintf("%d %s installed · %s in %s", installed, plural("archive", installed), formatBytes(totalDownloaded), formatDuration(elapsed))
	if failed > 0 {
		summary += fmt.Sprintf(" · %d failed", failed)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, downloadSuccessStyle.Render(summary))
	if installed > 0 && outputPath != "" {
		fmt.Fprintf(w, "%s %s\n", downloadMetaStyle.Render("Files installed in"), filepath.Join(outputPath, "dist"))
	}
}

func plural(word string, count int) string {
	if count == 1 {
		return word
	}
	return word + "s"
}

func displayDownloadTarget(target entity.Target) string {
	parts := make([]string, 0, 2)
	if target.HasGame() {
		parts = append(parts, target.Game.DisplayName())
	}
	if target.HasPlatform() {
		parts = append(parts, strings.ToUpper(string(target.Platform)))
	}
	if len(parts) == 0 {
		return "all games, all platforms"
	}
	return strings.Join(parts, " · ")
}
