//go:build !leafen_noapps

package app

import (
	"fmt"

	"github.com/spf13/cobra"
)

// The commands for the list of what Leafen reviewed of what people share by a
// link, `leafen share …`: check looks through one file for what stops it, and
// list makes the signed list of what passed (shared_list.go is what a server
// makes of it). They work on files, and open no data folder.

// RunShareCommand runs `leafen share …`.
func RunShareCommand(program string, args []string) int {
	root := &cobra.Command{Use: program, SilenceUsage: true}
	root.AddCommand(shareCommand())
	root.SetArgs(append([]string{"share"}, args...))
	if err := root.Execute(); err != nil {
		return 1
	}
	return 0
}

func shareCommand() *cobra.Command {
	command := &cobra.Command{Use: "share", Short: "Check what is shared by a link for Leafen’s reviewed list, and make that list",
		// Reached only by a word no command under it has, or by none, which asks for what there is.
		RunE: func(command *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("there's no command %s: `%s` lists what there is", leafenCommand("share "+args[0]), leafenCommand("share --help"))
			}
			return command.Help()
		},
	}
	command.AddCommand(shareCheckCommand(), shareListCommand())
	return command
}
