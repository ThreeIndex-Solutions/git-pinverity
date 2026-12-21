// Package cli defines the git-pinverity command line.
package cli

import (
	"fmt"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// Version can be set at build time with -ldflags. When it is not, the module
// version recorded by "go install" is used.
var Version = ""

func version() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

// NewRoot constructs the root command.
func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "git-pinverity",
		Short: "Block commits and pushes made with the wrong Git identity",
		Long: `git-pinverity stops commits and pushes that use the wrong identity or go to
the wrong place. Pin your identity to a clone, or commit a team policy to the
repository, then install the hooks. It runs locally and makes no network calls.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE:          func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	root.AddCommand(newInitCmd(), newPinCmd(), newHookCmd(), newVerifyCmd(), &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), "git-pinverity "+version())
			return err
		},
	})
	return root
}

// Execute runs the root command.
func Execute() error {
	return NewRoot().Execute()
}
