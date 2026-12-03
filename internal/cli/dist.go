package cli

import (
	"akh_file_sync/internal/config"
	"akh_file_sync/internal/dist"
	"akh_file_sync/internal/ui"
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

var distType = []string{"addon"}
var setVersion = ""
var setWorldName = "{name} {version}"

var distCmd = &cobra.Command{
	Use:   "dist [directory...]",
	Short: "Package addons (.mcaddon) and/or world (.mcworld) for distribution",
	Args:  cobra.ArbitraryArgs,
	PreRunE: func(cmd *cobra.Command, args []string) error {
		// dist type validation
		if len(distType) == 0 {
			return errors.New("invalid --type: must specify at least one of world, addon")
		}
		allowed := map[string]bool{
			"world": true,
			"addon": true,
		}

		for _, v := range distType {
			if !allowed[v] {
				return fmt.Errorf("invalid value %q for --type: must be one of world, addon", v)
			}
		}
		// setVersion validation (when explicitly provided)
		if cmd.Flags().Changed("set-version") || setVersion != "" {
			if err := dist.ValidateVersion(setVersion); err != nil {
				return err
			}
		}

		// only flag validation
		return validateOnly(only)
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		ui.Debug("run dist command", "args", args)
		cfg, err := config.GetConfig()
		if err != nil {
			return err
		}

		distOptions := dist.Options{
			Addons:       args,
			SetVersion:   setVersion,
			SetWorldName: setWorldName,
			Type:         distType,
			Only:         only,
		}

		if err := dist.Run(cfg, distOptions); err != nil {
			return err
		}

		ui.Success("successful dist")

		return nil
	},
}

func init() {
	rootCmd.AddCommand(distCmd)
	distCmd.Flags().StringVarP(&only, "only", "o", only, "Dist only addon type (behavior, resource, all)")
	distCmd.Flags().StringSliceVarP(&distType, "type", "t", distType, "Dist type (world, addon; repeatable or comma-separated, e.g. -t addon,world)")
	distCmd.Flags().StringVar(&setVersion, "set-version", "", "Set the version of the dist (default: addon manifest or package.json version)")
	distCmd.Flags().StringVar(&setWorldName, "set-world-name", setWorldName, "Set the world name of the dist. replace {name} : dirName , {version} : version")
}
