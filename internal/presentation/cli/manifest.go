package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// newManifestCommand builds the manifest command group over the wired
// manifest loader. The loader comes from the composition root so presentation
// stays free of infrastructure imports.
func newManifestCommand(manifests port.ManifestLoader) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "manifest",
		Short: "Work with declarative environment manifests",
		Long: `Validate declarative environment manifests before resolution.

A manifest describes the desired environment (game, platform, profile and/or
explicit components); it never contains download URLs or resolved versions.`,
	}
	cmd.AddCommand(newManifestValidateCommand(manifests))
	return cmd
}

// manifestValidationResult is the machine-readable contract of
// "manifest validate --json": a stable summary of what the manifest declares,
// or the actionable validation error.
type manifestValidationResult struct {
	Path          string                  `json:"path"`
	Valid         bool                    `json:"valid"`
	SchemaVersion int                     `json:"schema_version,omitempty"`
	Game          string                  `json:"game,omitempty"`
	Platform      string                  `json:"platform,omitempty"`
	Profile       string                  `json:"profile,omitempty"`
	Components    []manifestComponentJSON `json:"components,omitempty"`
	Error         string                  `json:"error,omitempty"`
}

type manifestComponentJSON struct {
	ID         string `json:"id"`
	Version    string `json:"version,omitempty"`
	Constraint string `json:"constraint,omitempty"`
}

func newManifestValidateCommand(manifests port.ManifestLoader) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "validate <path>",
		Short: "Validate an environment manifest document",
		Long: `Validate an environment manifest without resolving or downloading anything.

Exit codes:
  0  manifest is valid
  1  manifest could not be read
  2  manifest is invalid`,
		Example: `  go-rehlds-downloader manifest validate server.yaml
  go-rehlds-downloader manifest validate server.yaml --json`,
		Args:              cobra.ExactArgs(1),
		SilenceErrors:     true,
		SilenceUsage:      true,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(c *cobra.Command, args []string) error {
			out := c.OutOrStdout()
			errOut := c.ErrOrStderr()
			path := args[0]

			if manifests == nil {
				fmt.Fprintln(errOut, "error: manifest validation is not available in this build")
				return &ExitError{Code: 1}
			}

			m, err := manifests.LoadManifest(path)
			if err != nil {
				code := 1
				if errors.Is(err, entity.ErrInvalidManifest) {
					code = 2
				}
				res := manifestValidationResult{Path: path, Error: err.Error()}
				if asJSON {
					writeJSON(out, res)
				} else {
					fmt.Fprintf(errOut, "%s: invalid: %v\n", path, err)
				}
				return &ExitError{Code: code}
			}

			res := manifestValidationResult{
				Path:          path,
				Valid:         true,
				SchemaVersion: m.SchemaVersion,
				Game:          m.Game,
				Platform:      string(m.Platform),
				Profile:       m.Profile,
				Components:    make([]manifestComponentJSON, 0, len(m.Components)),
			}
			for _, req := range m.Components {
				res.Components = append(res.Components, manifestComponentJSON{ID: req.ID, Version: req.Version, Constraint: req.Constraint})
			}

			if asJSON {
				writeJSON(out, res)
				return nil
			}

			var b strings.Builder
			fmt.Fprintf(&b, "%s: valid\n", path)
			fmt.Fprintf(&b, "  schema:   v%d\n", m.SchemaVersion)
			if m.Game != "" {
				fmt.Fprintf(&b, "  game:     %s\n", m.Game)
			}
			if m.Platform != "" {
				fmt.Fprintf(&b, "  platform: %s\n", m.Platform)
			}
			if m.Profile != "" {
				fmt.Fprintf(&b, "  profile:  %s\n", m.Profile)
			}
			if len(res.Components) > 0 {
				b.WriteString("  components:\n")
				for _, comp := range res.Components {
					switch {
					case comp.Version != "":
						fmt.Fprintf(&b, "    - %s @%s (pin)\n", comp.ID, comp.Version)
					case comp.Constraint != "":
						fmt.Fprintf(&b, "    - %s %s (constraint)\n", comp.ID, comp.Constraint)
					default:
						fmt.Fprintf(&b, "    - %s (latest)\n", comp.ID)
					}
				}
			}
			fmt.Fprint(out, b.String())
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print a machine-readable JSON result")
	return cmd
}

func writeJSON(w io.Writer, v any) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return
	}
	_, _ = w.Write(append(data, '\n'))
}
