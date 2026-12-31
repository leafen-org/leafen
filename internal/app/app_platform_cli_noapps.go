//go:build leafen_noapps

package app

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/tryapps"
)

// RunAppCommand says this build has no app platform.
func RunAppCommand(string, []string) int {
	fmt.Fprintln(os.Stderr, "Error: this Leafen build has no app platform")
	return 1
}

// RunShareCommand says this build checks and makes no list of what is shared.
func RunShareCommand(string, []string) int {
	fmt.Fprintln(os.Stderr, "Error: this Leafen build has no commands for the reviewed list")
	return 1
}

// StartTryServer starts none: a build without apps has none to try.
func StartTryServer(context.Context, tryapps.Start) (*tryapps.Started, error) {
	return nil, errors.New("this Leafen build has no app platform")
}

// A build without the app platform has no `leafen app` commands.
func appCommand() *cobra.Command {
	return &cobra.Command{
		Use: "app", Short: "Leafen apps (not in this build)", Hidden: true, DisableFlagParsing: true,
		RunE: func(*cobra.Command, []string) error { return errors.New("this Leafen build has no app platform") },
	}
}
