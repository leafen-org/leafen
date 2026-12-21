package appkv

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// Command is one the store takes: its name, and whether it only reads.
type Command struct {
	Name  string `json:"name"`
	Reads bool   `json:"reads"`
}

// commandsFile is the one list of the commands. The guides and the SDK's
// types name them from it too (scripts/generate-app-store-commands.mjs).
//
//go:embed commands.json
var commandsFile []byte

// commands are the list's, by name.
var commands = func() map[string]Command {
	listed := []Command{}
	if err := json.Unmarshal(commandsFile, &listed); err != nil {
		panic("the app store's commands: " + err.Error())
	}
	byName := make(map[string]Command, len(listed))
	for _, each := range listed {
		byName[each.Name] = each
	}
	return byName
}()

// commandNamed is the command a request names, in capitals or not.
func commandNamed(name string) (Command, bool) {
	command, taken := commands[strings.ToUpper(strings.TrimSpace(name))]
	return command, taken
}

// Reads says a request changes nothing: one an action that only reads may make.
func (request Request) Reads() bool {
	command, taken := commandNamed(request.Command)
	return taken && command.Reads
}
