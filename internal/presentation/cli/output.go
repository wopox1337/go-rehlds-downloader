package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

var (
	versionValueStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#FFFFFF")).
				Background(helpAccent).
				Padding(0, 1)
	componentHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#FFFFFF")).
				Background(helpAccent).
				Padding(0, 1)
	componentIDStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color(helpFlagColor))
	componentNameStyle = lipgloss.NewStyle().Bold(true)
	componentMetaStyle = lipgloss.NewStyle().Foreground(helpMuted)
)

const (
	componentIDWidth        = 20
	componentNameWidth      = 22
	componentPlatformsWidth = 18
	componentArchivesWidth  = 10
)

// renderVersion formats both the version command and Cobra's --version output.
func renderVersion(name, version string) string {
	return fmt.Sprintf("%s\n%s %s\n%s\n",
		helpTitleStyle.Render("ReHLDS Downloader"),
		componentMetaStyle.Render(name+" version"), versionValueStyle.Render(version),
		componentMetaStyle.Render("Latest ReHLDS ecosystem release downloader"),
	)
}

// printComponents renders a scannable catalog whose IDs can be copied straight
// into --component. Source URLs are intentionally omitted: they are catalog
// implementation details, while platform coverage and archive count affect a run.
func printComponents(w io.Writer, programName string, components []entity.Component) {
	fmt.Fprintln(w, helpTitleStyle.Render("Available components"))
	fmt.Fprintf(w, "%s\n\n", componentMetaStyle.Render(fmt.Sprintf("%d components · choose IDs with --component", len(components))))

	fmt.Fprintln(w, componentHeaderRow("ID", "COMPONENT", "PLATFORMS", "ARCHIVES"))
	for _, component := range components {
		fmt.Fprintln(w, componentRow(component))
	}

	fmt.Fprintln(w)
	fmt.Fprintf(w, "%s %s\n", helpPromptStyle.Render("›"), componentMetaStyle.Render(fmt.Sprintf("%s --component rehlds,reapi", programName)))
}

func componentHeaderRow(id, name, platforms, archives string) string {
	return lipgloss.JoinHorizontal(lipgloss.Top,
		componentHeaderStyle.Width(componentIDWidth).Render(id),
		componentHeaderStyle.Width(componentNameWidth).Render(name),
		componentHeaderStyle.Width(componentPlatformsWidth).Render(platforms),
		componentHeaderStyle.Width(componentArchivesWidth).Render(archives),
	)
}

func componentRow(component entity.Component) string {
	return lipgloss.JoinHorizontal(lipgloss.Top,
		componentIDStyle.Width(componentIDWidth+2).Render(component.ID),
		componentNameStyle.Width(componentNameWidth+2).Render(component.Name),
		componentMetaStyle.Width(componentPlatformsWidth+2).Render(componentPlatforms(component.SupportedOS)),
		componentMetaStyle.Width(componentArchivesWidth+2).Render(fmt.Sprintf("%d", len(component.Sources))),
	)
}

func componentPlatforms(platforms []entity.OS) string {
	if len(platforms) == 0 {
		return "Any"
	}

	labels := make([]string, 0, len(platforms))
	for _, platform := range platforms {
		switch platform {
		case entity.OSLinux:
			labels = append(labels, "Linux")
		case entity.OSWin32:
			labels = append(labels, "Windows")
		default:
			labels = append(labels, string(platform))
		}
	}
	return strings.Join(labels, ", ")
}
