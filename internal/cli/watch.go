package cli

import (
	"akh_file_sync/internal/config"
	"akh_file_sync/internal/ui"
	"akh_file_sync/internal/watch"
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
)

var watchCmd = &cobra.Command{
	Use:   "watch [directory...]",
	Short: "Watch for changes and automatically build and sync packs",
	Args:  cobra.ArbitraryArgs,
	PreRunE: func(cmd *cobra.Command, args []string) error {
		return validateOnly(only)
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.GetConfig()
		if err != nil {
			ui.Error(err.Error())
			os.Exit(1)
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		watchOpts := watch.Options{
			Addons:      args,
			Development: developmentFlag,
			Only:        only,
		}
		if err := watch.Run(ctx, cfg, watchOpts); err != nil {
			ui.Error(err.Error())
			os.Exit(1)
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(watchCmd)
	watchCmd.Flags().BoolVarP(&developmentFlag, "development", "d", false, "Build the project in development mode")
	watchCmd.Flags().StringVarP(&only, "only", "o", only, "Watch only addon type (behavior , resource, all)")
}
