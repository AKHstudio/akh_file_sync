package cli

import (
	"akh_file_sync/internal/initcmd"
	"akh_file_sync/internal/ui"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// isInteractiveInput reports whether r is attached to an interactive terminal.
// Package-internal function variable so tests can exercise interactive prompting
// deterministically with an in-memory reader.
var isInteractiveInput = func(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

func newInitCmd() *cobra.Command {
	var (
		yesFlag   bool
		nameFlag  string
		descFlag  string
		langFlag  string
		packFlag  string
		gitFlag   bool
		noGitFlag bool
		forceFlag bool
	)

	cmd := &cobra.Command{
		Use:   "init [directory]",
		Short: "Initialize a new Minecraft Bedrock addon project",
		Args:  cobra.MaximumNArgs(1),
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("git") && cmd.Flags().Changed("no-git") {
				return fmt.Errorf("cannot specify both --git and --no-git")
			}
			if cmd.Flags().Changed("lang") {
				l := strings.ToLower(strings.TrimSpace(langFlag))
				if l != "ts" && l != "js" {
					return fmt.Errorf("invalid value %q for --lang: must be one of ts, js", langFlag)
				}
			}
			if cmd.Flags().Changed("pack") {
				p := strings.ToLower(strings.TrimSpace(packFlag))
				if p != "all" && p != "behavior" && p != "resource" {
					return fmt.Errorf("invalid value %q for --pack: must be one of all, behavior, resource", packFlag)
				}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			targetDir := "."
			if len(args) == 1 {
				targetDir = args[0]
			}

			opts := initcmd.DefaultOptions(targetDir)
			opts.Force = forceFlag

			skip := make(map[string]bool)
			if cmd.Flags().Changed("name") {
				opts.Name = nameFlag
				skip["name"] = true
			}
			if cmd.Flags().Changed("description") {
				opts.Description = descFlag
				skip["description"] = true
			}
			if cmd.Flags().Changed("lang") {
				opts.Lang = langFlag
				skip["lang"] = true
			}
			if cmd.Flags().Changed("pack") {
				opts.Pack = packFlag
				skip["pack"] = true
			}
			if noGitFlag {
				opts.GitInit = false
				skip["git"] = true
			} else if cmd.Flags().Changed("git") {
				opts.GitInit = gitFlag
				skip["git"] = true
			}

			if !yesFlag && isInteractiveInput(cmd.InOrStdin()) {
				prompted, err := initcmd.PromptOptions(cmd.InOrStdin(), cmd.OutOrStdout(), opts, skip)
				if err != nil {
					return err
				}
				opts = prompted
			}

			res, err := initcmd.Run(opts)
			if err != nil {
				return err
			}

			ui.Success("initialized addon project", "dir", res.TargetDir, "addon", res.AddonID, "files", len(res.CreatedFiles))
			if res.GitInitialized {
				ui.Info("initialized git repository", "dir", res.TargetDir)
			}
			return nil
		},
	}

	cmd.Flags().BoolVarP(&yesFlag, "yes", "y", false, "Skip interactive prompts and use defaults")
	cmd.Flags().StringVar(&nameFlag, "name", "", "Addon display name (defaults to directory name)")
	cmd.Flags().StringVar(&descFlag, "description", "", "Addon description")
	cmd.Flags().StringVar(&langFlag, "lang", "ts", "Script language (ts, js)")
	cmd.Flags().StringVar(&packFlag, "pack", "all", "Pack types to generate (all, behavior, resource)")
	cmd.Flags().BoolVar(&gitFlag, "git", true, "Initialize a git repository if one does not exist")
	cmd.Flags().BoolVar(&noGitFlag, "no-git", false, "Skip git repository initialization")
	cmd.Flags().BoolVar(&forceFlag, "force", false, "Overwrite files in a non-empty target directory")

	return cmd
}
