package cli

import (
	"akh_file_sync/internal/build"
	"akh_file_sync/internal/config"
	"akh_file_sync/internal/link"
	"akh_file_sync/internal/ui"

	"github.com/spf13/cobra"
)

func newAsyncCmd() *cobra.Command {
	only := "all"

	cmd := &cobra.Command{
		Use:   "async [directory...]",
		Short: "Unlink synced addons from the Minecraft development packs directory",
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
				Addons: args,
				Only:   only,
			}
			if err := link.Unlink(cfg, buildOpts); err != nil {
				return err
			}

			ui.Success("successful async")
			return nil
		},
	}

	cmd.Flags().StringVarP(&only, "only", "o", only, "Unlink only addon type (behavior, resource, all)")

	return cmd
}
