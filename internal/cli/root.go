package cli

import (
	"akh_file_sync/internal/ui"
	"context"
	"fmt"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// version can be overridden at link time via:
// -ldflags "-X akh_file_sync/internal/cli.version=v1.2.3"
var version = "dev"

func resolveVersion() string {
	if version != "" && version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info != nil {
		if info.Main.Version != "" && info.Main.Version != "(devel)" {
			return info.Main.Version
		}
	}
	return "dev"
}

// NewRootCmd constructs a fresh, isolated root Cobra command with all subcommands
// and local flag bindings.
func NewRootCmd() *cobra.Command {
	var debugFlag bool

	cmd := &cobra.Command{
		Use:           "akhsync",
		Short:         "A CLI tool to build, sync, watch, and distribute Minecraft Bedrock addons",
		Version:       resolveVersion(),
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			ui.Init(debugFlag)
			return nil
		},
	}

	cmd.PersistentFlags().BoolVar(&debugFlag, "debug", false, "Run debug mode")

	cmd.AddCommand(
		newInitCmd(),
		newBuildCmd(),
		newSyncCmd(),
		newAsyncCmd(),
		newDistCmd(),
		newWatchCmd(),
	)

	return cmd
}

func Execute() error {
	return ExecuteContext(context.Background())
}

func ExecuteContext(ctx context.Context) error {
	return NewRootCmd().ExecuteContext(ctx)
}

func validateOnly(v string) error {
	if v != "behavior" && v != "resource" && v != "all" {
		return fmt.Errorf("invalid value %q for --only: must be one of behavior, resource, all", v)
	}
	return nil
}
