package cli

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

const (
	helpAccentLight = "#FF8C00"
	helpAccentDark  = "#FFA94D"
	helpFlagColor   = "#3DB4F2"
	helpOkColor     = "#2ECC71"
	helpErrColor    = "#FF6B6B"
	helpMutedLight  = "#6E6E6E"
	helpMutedDark   = "#8B8B8B"
)

var (
	helpAccent = lipgloss.AdaptiveColor{Light: helpAccentLight, Dark: helpAccentDark}
	helpMuted  = lipgloss.AdaptiveColor{Light: helpMutedLight, Dark: helpMutedDark}

	helpTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(helpAccent)

	helpSectionStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(helpAccent)

	helpUsageStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(helpAccent).
			Padding(0, 1)

	helpFlagStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(helpFlagColor))

	helpPromptStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(helpOkColor))

	helpMutedStyle = lipgloss.NewStyle().
			Foreground(helpMuted)

	okLabelStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(helpOkColor))

	failLabelStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(helpErrColor))

	cmdErrorStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(helpErrColor))
)

// flagLineRe matches a flag usage line: the leading flag tokens (e.g.
// "--all" or "-h, --help") followed by the column padding and description.
var flagLineRe = regexp.MustCompile(`^( {2}(?:-\w, )?--[\w-]+)(\s+.*)$`)

// renderHelp renders the CLI --help screen with lipgloss styling.
func renderHelp(cmd *cobra.Command) string {
	var b strings.Builder

	b.WriteString(helpTitleStyle.Render(cmd.Short))
	b.WriteString("\n\n")
	b.WriteString(cmd.Long)
	b.WriteString("\n\n")

	b.WriteString(helpSectionStyle.Render("Usage:"))
	b.WriteString("\n  ")
	b.WriteString(helpUsageStyle.Render(cmd.UseLine()))
	b.WriteString("\n\n")

	if cmd.HasExample() {
		b.WriteString(helpSectionStyle.Render("Examples:"))
		b.WriteString("\n")
		b.WriteString(styleExample(cmd.Example))
		b.WriteString("\n\n")
	}

	if cmd.HasAvailableSubCommands() {
		b.WriteString(helpSectionStyle.Render("Commands:"))
		b.WriteString("\n")
		b.WriteString(styleCommands(cmd))
		b.WriteString("\n\n")
	}

	b.WriteString(helpSectionStyle.Render("Flags:"))
	b.WriteString("\n")
	b.WriteString(styleFlagUsages(cmd.Flags().FlagUsages()))

	return b.String()
}

// styleCommands lists the available subcommands (completion, help, version)
// with the command names highlighted like flags.
func styleCommands(cmd *cobra.Command) string {
	var b strings.Builder
	for _, sub := range cmd.Commands() {
		if !sub.IsAvailableCommand() && sub.Name() != "help" {
			continue
		}
		b.WriteString("  ")
		b.WriteString(helpFlagStyle.Render(sub.Name()))
		b.WriteString(strings.Repeat(" ", 13-len(sub.Name())))
		b.WriteString(sub.Short)
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// styleExample renders example command lines as shell prompts with the program
// name highlighted in the accent color.
func styleExample(example string) string {
	lines := strings.Split(strings.TrimRight(example, "\n"), "\n")
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		name, rest := trimmed, ""
		if idx := strings.IndexByte(trimmed, ' '); idx >= 0 {
			name, rest = trimmed[:idx], trimmed[idx:]
		}
		lines[i] = helpPromptStyle.Render("$ ") + helpFlagStyle.Render(name) + rest
	}
	return strings.Join(lines, "\n")
}

// styleFlagUsages colors the flag tokens (name + shorthand) while keeping the
// plain-text column alignment, since ANSI codes take no terminal width.
func styleFlagUsages(usages string) string {
	lines := strings.Split(strings.TrimRight(usages, "\n"), "\n")
	for i, line := range lines {
		if m := flagLineRe.FindStringSubmatch(line); m != nil {
			lines[i] = helpFlagStyle.Render(m[1]) + m[2]
		}
	}
	return strings.Join(lines, "\n")
}

// printCmdError reports a CLI usage error to stderr with a colored prefix and
// a "Run '... --help'" hint.
func printCmdError(cmd *cobra.Command, msg string) {
	cmd.PrintErrln(cmdErrorStyle.Render(cmd.ErrPrefix()), msg)
	cmd.PrintErrf("%s\n", helpMutedStyle.Render(fmt.Sprintf("Run '%v --help' for usage.", cmd.CommandPath())))
}
