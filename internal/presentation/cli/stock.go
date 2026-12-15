package cli

import (
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/stock"
)

func newStockCommand(run func(*cobra.Command, stock.Command) (stock.Result, error)) *cobra.Command {
	var options stock.Command
	cmd := &cobra.Command{
		Use:     "stock",
		Short:   "Install a clean GoldSrc dedicated server",
		Long:    "Download one verified GoldSrc server archive without SteamCMD or addons. An existing dist/ is never updated by this command.",
		Example: "  go-rehlds-downloader stock --game cstrike --os linux --output ./server\n  go-rehlds-downloader stock --game dod --os windows --branch steam_legacy",
		Args:    noPositionalArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			last := time.Time{}
			reported := false
			options.Progress = func(_ string, done, total int64, _ string) {
				if time.Since(last) >= 500*time.Millisecond || done == total {
					last, reported = time.Now(), true
					fmt.Fprintf(c.ErrOrStderr(), "\rDownloading verified stock build: %.1f / %.1f MiB", float64(done)/(1<<20), float64(total)/(1<<20))
				}
			}
			result, err := run(c, options)
			if reported {
				fmt.Fprintln(c.ErrOrStderr())
			}
			if err != nil {
				printCmdError(c, err.Error())
				code := 1
				if errors.Is(err, stock.ErrInvalidTarget) {
					code = 2
				}
				return &ExitError{Code: code}
			}
			fmt.Fprintf(c.OutOrStdout(), "Installed %s in %s\n", result.Asset.Name, result.Directory)
			return nil
		},
	}
	flags := cmd.Flags()
	flags.StringVarP(&options.Game, "game", "g", "", "target game: valve, cstrike, dod, tfc, dmc, ricochet, gearbox, czero")
	flags.StringVarP(&options.Platform, "os", "O", "", "target OS: linux or windows (win32 is accepted)")
	flags.StringVar(&options.Branch, "branch", "public", "Steam branch: public or steam_legacy")
	flags.StringVarP(&options.Output, "output", "o", "", "output parent; a new dist/ is created inside it")
	flags.String("log-level", "", "log level: debug, info, warn, error")
	flags.String("rate-limit", "", "throttle downloads (e.g. 500k, 2m)")
	return cmd
}
