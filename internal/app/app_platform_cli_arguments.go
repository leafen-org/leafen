//go:build !leafen_noapps

package app

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// What `leafen app …` prints for a person to type next — the next commands,
// a "run … first", the usage a missing argument asks for — is a command they
// copy as it is: a folder or file in it is the shell's one word, quoted as
// the data folder's is (typedDirWord), and what the command can't know, such
// as which key file is theirs, alone stands in angle brackets.

// appTypedCommand is `leafen app <words>`, each word typed as one.
func appTypedCommand(command string, words ...string) string {
	line := "app " + command
	for _, word := range words {
		line += " " + typedDirWord(word)
	}
	return leafenCommand(line)
}

// appArguments checks a command's arguments: one, what (required), or at
// most one (a folder, "." when left out); what is a name such as "app
// folder", which the words around it give its article. A missing one is
// asked for in the command's usage; words a shell split — a name with a
// space, unquoted — come back as the command with them as one word, the
// flags given kept.
func appArguments(what string, required bool) cobra.PositionalArgs {
	return func(command *cobra.Command, args []string) error {
		switch {
		case len(args) == 0 && required:
			return fmt.Errorf("give the %s: %s", what, leafenCommand("app "+command.Use))
		case len(args) > 1:
			line := appTypedCommand(command.Name(), strings.Join(args, " "))
			command.Flags().Visit(func(flag *pflag.Flag) {
				if flag.Value.Type() == "bool" {
					line += " --" + flag.Name
				} else {
					line += " --" + flag.Name + " " + typedDirWord(flag.Value.String())
				}
			})
			return fmt.Errorf("give one %s, in quotes when it has a space: %s", what, line)
		}
		return nil
	}
}
