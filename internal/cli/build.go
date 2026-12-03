package cli

import (
	"akh_file_sync/internal/build"
	"akh_file_sync/internal/config"
	"akh_file_sync/internal/ui"

	"github.com/spf13/cobra"
)

func newBuildCmd() *cobra.Command {
	var developmentFlag bool
	only := "all"

	cmd := &cobra.Command{
		Use:   "build [directory...]",
		Short: "Build the project",
		Args:  cobra.ArbitraryArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			return validateOnly(only)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.GetConfig()
			if err != nil {
				return err
			}

			if err := build.Run(cfg, build.Options{
				Addons:      args,
				Development: developmentFlag,
				Only:        only,
			}); err != nil {
				return err
			}

			ui.Success("successful build")
			return nil
		},
	}

	cmd.Flags().BoolVarP(&developmentFlag, "development", "d", false, "Build the project in development mode")
	cmd.Flags().StringVarP(&only, "only", "o", only, "Build only addon type (behavior, resource, all)")

	return cmd
}
