package cli

import (
	"akh_file_sync/internal/build"
	"akh_file_sync/internal/config"
	"akh_file_sync/internal/link"
	"akh_file_sync/internal/ui"

	"github.com/spf13/cobra"
)

func newSyncCmd() *cobra.Command {
	var developmentFlag bool
	var noBuildFlag bool
	only := "all"

	cmd := &cobra.Command{
		Use:   "sync [directory...]",
		Short: "Build and link addons to the Minecraft development packs directory",
		Args:  cobra.ArbitraryArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			return validateOnly(only)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.GetConfig()
			if err != nil {
				return err
			}

			buildOpts := build.Options{
				Addons:      args,
				Development: developmentFlag,
				Only:        only,
			}
			if !noBuildFlag {
				if err := build.Run(cfg, buildOpts); err != nil {
					return err
				}
				ui.Success("successful build. syncing...")
			}
			if err := link.Link(cfg, buildOpts); err != nil {
				return err
			}

			ui.Success("successful sync")
			return nil
		},
	}

	cmd.Flags().BoolVarP(&developmentFlag, "development", "d", false, "Build the project in development mode")
	cmd.Flags().StringVarP(&only, "only", "o", only, "Sync only addon type (behavior, resource, all)")
	cmd.Flags().BoolVar(&noBuildFlag, "no-build", false, "Do not build the project before syncing")

	return cmd
}
