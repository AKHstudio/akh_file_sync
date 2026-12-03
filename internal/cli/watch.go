package cli

import (
	"akh_file_sync/internal/config"
	"akh_file_sync/internal/watch"
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
)

func newWatchCmd() *cobra.Command {
	var developmentFlag bool
	only := "all"

	cmd := &cobra.Command{
		Use:   "watch [directory...]",
		Short: "Watch for changes and automatically build and sync packs",
		Args:  cobra.ArbitraryArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			return validateOnly(only)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.GetConfig()
			if err != nil {
				return err
			}

			parentCtx := cmd.Context()
			if parentCtx == nil {
				parentCtx = context.Background()
			}
			ctx, stop := signal.NotifyContext(parentCtx, os.Interrupt, syscall.SIGTERM)
			defer stop()

			watchOpts := watch.Options{
				Addons:      args,
				Development: developmentFlag,
				Only:        only,
			}
			return watch.Run(ctx, cfg, watchOpts)
		},
	}

	cmd.Flags().BoolVarP(&developmentFlag, "development", "d", false, "Build the project in development mode")
	cmd.Flags().StringVarP(&only, "only", "o", only, "Watch only addon type (behavior, resource, all)")

	return cmd
}
